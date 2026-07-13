package game

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type Client struct {
	id             string
	conn           *websocket.Conn
	send           chan any
	cancel         context.CancelFunc
	windowStarted  time.Time
	windowMessages int
	lastInput      time.Time
}

type RoomOptions struct {
	MaxConnections     int
	MaxProfiles        int
	NewProfilesPerHour int
	ProfileRetention   time.Duration
	TrustProxyHeaders  bool
	OriginPatterns     []string
}

func DefaultRoomOptions() RoomOptions {
	return RoomOptions{
		MaxConnections: 128, MaxProfiles: 10_000, NewProfilesPerHour: 12,
		ProfileRetention: 90 * 24 * time.Hour,
		OriginPatterns:   []string{"localhost:*", "127.0.0.1:*", "[::1]:*"},
	}
}

type Room struct {
	world       *World
	logger      *slog.Logger
	mu          sync.RWMutex
	clients     map[string]*Client
	options     RoomOptions
	admissionMu sync.Mutex
	admissions  map[string][]time.Time
	stop        chan struct{}
	done        chan struct{}
}

func NewRoom(world *World, logger *slog.Logger) *Room {
	return NewRoomWithOptions(world, logger, DefaultRoomOptions())
}

func NewRoomWithOptions(world *World, logger *slog.Logger, options RoomOptions) *Room {
	if options.OriginPatterns == nil {
		options.OriginPatterns = DefaultRoomOptions().OriginPatterns
	}
	return &Room{world: world, logger: logger, clients: map[string]*Client{}, options: options,
		admissions: map[string][]time.Time{}, stop: make(chan struct{}), done: make(chan struct{})}
}

func (r *Room) Start() { go r.loop() }

func (r *Room) Stop() {
	select {
	case <-r.stop:
	default:
		close(r.stop)
	}
	<-r.done
	r.mu.Lock()
	for _, client := range r.clients {
		client.cancel()
		client.conn.Close(websocket.StatusGoingAway, "server stopping")
	}
	r.clients = map[string]*Client{}
	r.mu.Unlock()
	if err := r.world.ForceSave(); err != nil {
		r.logger.Error("final save failed", "error", err)
	}
}

func (r *Room) loop() {
	defer close(r.done)
	tick := time.NewTicker(time.Second / TickRate)
	save := time.NewTicker(5 * time.Second)
	prune := time.NewTicker(30 * time.Minute)
	defer tick.Stop()
	defer save.Stop()
	defer prune.Stop()
	last := time.Now()
	ticks := 0
	for {
		select {
		case now := <-tick.C:
			resetProfiles := r.world.Tick(now, now.Sub(last))
			last = now
			for _, id := range resetProfiles {
				if player := r.world.Player(id); player != nil {
					r.sendToPlayer(id, Event{Type: "state", Payload: player})
				}
			}
			ticks++
			if ticks%(TickRate/SnapshotRate) == 0 {
				snapshot, err := json.Marshal(r.world.Snapshot(now))
				if err != nil {
					r.logger.Error("snapshot encode failed", "error", err)
				} else {
					r.broadcast(json.RawMessage(snapshot))
				}
			}
		case <-save.C:
			if err := r.world.SaveIfDirty(); err != nil {
				r.logger.Error("periodic save failed", "error", err)
			}
		case now := <-prune.C:
			if r.options.ProfileRetention > 0 {
				if removed := r.world.PruneInactive(now.Add(-r.options.ProfileRetention)); removed > 0 {
					r.logger.Info("pruned inactive player profiles", "count", removed)
				}
			}
		case <-r.stop:
			return
		}
	}
}

func (r *Room) ServeWS(response http.ResponseWriter, request *http.Request) {
	token, err := SessionToken(request)
	if err != nil {
		http.Error(response, "initialize a guest session before joining the town", http.StatusUnauthorized)
		return
	}
	now := time.Now().UTC()
	id := playerID(token)
	isNewProfile := !r.world.HasProfileToken(token)
	ip := remoteIP(request, r.options.TrustProxyHeaders)

	r.admissionMu.Lock()
	r.mu.RLock()
	_, replacing := r.clients[id]
	connectionCount := len(r.clients)
	r.mu.RUnlock()
	if !replacing && r.options.MaxConnections > 0 && connectionCount >= r.options.MaxConnections {
		r.admissionMu.Unlock()
		http.Error(response, "the town is currently full", http.StatusServiceUnavailable)
		return
	}
	if isNewProfile && r.options.MaxProfiles > 0 && r.world.ProfileCount() >= r.options.MaxProfiles {
		r.admissionMu.Unlock()
		http.Error(response, "the town cannot create more guest profiles", http.StatusServiceUnavailable)
		return
	}
	if isNewProfile && !r.allowNewProfileLocked(ip, now) {
		r.admissionMu.Unlock()
		http.Error(response, "too many new guest profiles from this address", http.StatusTooManyRequests)
		return
	}
	connection, err := websocket.Accept(response, request, &websocket.AcceptOptions{
		CompressionMode: websocket.CompressionContextTakeover,
		OriginPatterns:  r.options.OriginPatterns,
	})
	if err != nil {
		r.admissionMu.Unlock()
		r.logger.Warn("websocket accept failed", "error", err)
		return
	}
	connection.SetReadLimit(16 * 1024)
	player := r.world.Connect(token, request.URL.Query().Get("name"), request.URL.Query().Get("color"))
	if isNewProfile {
		r.admissions[ip] = append(r.admissions[ip], now)
	}
	r.admissionMu.Unlock()
	ctx, cancel := context.WithCancel(request.Context())
	client := &Client{id: player.ID, conn: connection, send: make(chan any, 96), cancel: cancel}

	r.mu.Lock()
	if prior := r.clients[player.ID]; prior != nil {
		prior.cancel()
		prior.conn.Close(websocket.StatusPolicyViolation, "player connected in another window")
	}
	r.clients[player.ID] = client
	r.mu.Unlock()

	r.logger.Info("player joined", "player", player.ID, "name", player.Name)
	go r.writeLoop(ctx, client)
	client.send <- Welcome{Type: "welcome", Self: player, Quests: player.Quests, Recipes: Recipes, Catalog: Catalog}
	client.send <- r.world.Snapshot(time.Now())
	r.broadcast(Event{Type: "presence", Player: player.ID, Name: player.Name, Message: player.Name + " arrived in town."})

	err = r.readLoop(ctx, client)
	cancel()
	r.mu.Lock()
	if r.clients[player.ID] == client {
		delete(r.clients, player.ID)
		r.world.Disconnect(player.ID)
		r.broadcastLocked(Event{Type: "presence", Player: player.ID, Name: player.Name, Message: player.Name + " headed home."})
	}
	r.mu.Unlock()
	if websocket.CloseStatus(err) != websocket.StatusNormalClosure && websocket.CloseStatus(err) != websocket.StatusGoingAway && err != nil {
		r.logger.Debug("player websocket closed", "player", player.ID, "error", err)
	}
}

func (r *Room) allowNewProfileLocked(ip string, now time.Time) bool {
	if r.options.NewProfilesPerHour <= 0 {
		return true
	}
	cutoff := now.Add(-time.Hour)
	recent := r.admissions[ip][:0]
	for _, admitted := range r.admissions[ip] {
		if admitted.After(cutoff) {
			recent = append(recent, admitted)
		}
	}
	r.admissions[ip] = recent
	return len(recent) < r.options.NewProfilesPerHour
}

func remoteIP(request *http.Request, trustProxy bool) string {
	address := request.RemoteAddr
	if trustProxy {
		if forwarded := request.Header.Get("X-Forwarded-For"); forwarded != "" {
			address = strings.TrimSpace(strings.Split(forwarded, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(address)
	if err == nil {
		return host
	}
	return address
}

func (r *Room) readLoop(ctx context.Context, client *Client) error {
	for {
		var command Command
		if err := wsjson.Read(ctx, client.conn, &command); err != nil {
			return err
		}
		now := time.Now().UTC()
		if client.windowStarted.IsZero() || now.Sub(client.windowStarted) >= time.Second {
			client.windowStarted = now
			client.windowMessages = 0
		}
		client.windowMessages++
		if client.windowMessages > 120 {
			_ = client.conn.Close(websocket.StatusPolicyViolation, "command rate exceeded")
			return errors.New("client command rate exceeded")
		}
		if command.Type == "input" {
			if now.Sub(client.lastInput) >= 10*time.Millisecond {
				client.lastInput = now
				r.world.SetInputAt(client.id, command, now)
			}
			continue
		}
		for _, event := range r.world.Handle(client.id, command) {
			if event.Type == "chat" || event.Type == "emote" {
				r.broadcast(event)
			} else {
				r.send(client, event)
			}
		}
	}
}

func (r *Room) writeLoop(ctx context.Context, client *Client) {
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case payload := <-client.send:
			writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writeCtx, client.conn, payload)
			cancel()
			if err != nil {
				client.cancel()
				return
			}
		case <-ping.C:
			pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := client.conn.Ping(pingCtx)
			cancel()
			if err != nil {
				client.cancel()
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (r *Room) send(client *Client, payload any) {
	select {
	case client.send <- payload:
	default:
		client.cancel()
	}
}

func (r *Room) sendToPlayer(id string, payload any) {
	r.mu.RLock()
	client := r.clients[id]
	r.mu.RUnlock()
	if client != nil {
		r.send(client, payload)
	}
}

func (r *Room) broadcast(payload any) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	r.broadcastLocked(payload)
}

func (r *Room) broadcastLocked(payload any) {
	for _, client := range r.clients {
		select {
		case client.send <- payload:
		default:
			// A slow client should never stall the authoritative room.
			client.cancel()
		}
	}
}

func WriteJSON(response http.ResponseWriter, status int, payload any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(status)
	_ = json.NewEncoder(response).Encode(payload)
}
