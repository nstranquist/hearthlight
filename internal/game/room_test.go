package game

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestRoomBroadcastsChatAndAuthoritativeMovement(t *testing.T) {
	world := newTestWorld(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	room := NewRoom(world, logger)
	room.Start()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", room.ServeWS)
	server := httptest.NewServer(mux)
	defer func() {
		room.Stop()
		server.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	base := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?"
	first, _, err := websocket.Dial(ctx, base+"name=Fern&color=mint", guestDialOptions("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close(websocket.StatusNormalClosure, "test complete")
	second, _, err := websocket.Dial(ctx, base+"name=River&color=sky", guestDialOptions("BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close(websocket.StatusNormalClosure, "test complete")

	welcome := readUntilType(t, ctx, first, "welcome")
	var firstWelcome Welcome
	if err := json.Unmarshal(welcome, &firstWelcome); err != nil {
		t.Fatal(err)
	}
	_ = readUntilType(t, ctx, second, "welcome")

	if err := wsjson.Write(ctx, first, Command{Type: "chat", Text: "Meet me by the fountain!"}); err != nil {
		t.Fatal(err)
	}
	for index, connection := range []*websocket.Conn{first, second} {
		payload := readUntilType(t, ctx, connection, "chat")
		var event Event
		if err := json.Unmarshal(payload, &event); err != nil {
			t.Fatal(err)
		}
		if event.Text != "Meet me by the fountain!" || event.Name != "Fern" {
			t.Fatalf("client %d received %#v", index, event)
		}
	}

	if err := wsjson.Write(ctx, first, Command{Type: "input", Seq: 1, DX: 1, DZ: 0, Running: true}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	moved := false
	for time.Now().Before(deadline) {
		payload := readUntilType(t, ctx, first, "snapshot")
		var snapshot Snapshot
		if err := json.Unmarshal(payload, &snapshot); err != nil {
			t.Fatal(err)
		}
		for _, player := range snapshot.Players {
			if player.ID == firstWelcome.Self.ID && player.X > firstWelcome.Self.X+0.2 {
				moved = true
				break
			}
		}
		if moved {
			break
		}
	}
	if !moved {
		t.Fatal("authoritative room snapshots never reflected player input")
	}
}

func TestRoomRejectsMissingSessionCookie(t *testing.T) {
	world := newTestWorld(t)
	room := NewRoom(world, slog.New(slog.NewTextHandler(io.Discard, nil)))
	request := httptest.NewRequest(http.MethodGet, "/ws?token=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", nil)
	response := httptest.NewRecorder()
	room.ServeWS(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestRoomEnforcesConnectionCapBeforeUpgrade(t *testing.T) {
	world := newTestWorld(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	room := NewRoomWithOptions(world, logger, RoomOptions{MaxConnections: 1, MaxProfiles: 10, NewProfilesPerHour: 10})
	room.Start()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws", room.ServeWS)
	server := httptest.NewServer(mux)
	defer func() {
		room.Stop()
		server.Close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?name=First&color=mint"
	first, _, err := websocket.Dial(ctx, url, guestDialOptions("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close(websocket.StatusNormalClosure, "test complete")
	_ = readUntilType(t, ctx, first, "welcome")
	_, response, err := websocket.Dial(ctx, url, guestDialOptions("BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"))
	if err == nil || response == nil || response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("second connection: err=%v response=%v", err, response)
	}
	_ = response.Body.Close()
}

func TestRoomEnforcesProfileCapAndNewProfileRate(t *testing.T) {
	world := newTestWorld(t)
	existing := world.Connect("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "Existing", "mint")
	world.Disconnect(existing.ID)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	room := NewRoomWithOptions(world, logger, RoomOptions{MaxConnections: 10, MaxProfiles: 1, NewProfilesPerHour: 1})
	request := httptest.NewRequest(http.MethodGet, "/ws?name=New&color=sky", nil)
	request.RemoteAddr = "192.0.2.25:45000"
	request.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"})
	response := httptest.NewRecorder()
	room.ServeWS(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("profile cap status = %d", response.Code)
	}

	room.options.MaxProfiles = 10
	room.admissions["192.0.2.25"] = []time.Time{time.Now().UTC()}
	response = httptest.NewRecorder()
	room.ServeWS(response, request)
	if response.Code != http.StatusTooManyRequests {
		t.Fatalf("new-profile rate status = %d", response.Code)
	}
}

func TestRemoteIPOnlyTrustsForwardingWhenConfigured(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/ws", nil)
	request.RemoteAddr = "192.0.2.10:4567"
	request.Header.Set("X-Forwarded-For", "198.51.100.7, 192.0.2.10")
	if got := remoteIP(request, false); got != "192.0.2.10" {
		t.Fatalf("untrusted forwarded address = %q", got)
	}
	if got := remoteIP(request, true); got != "198.51.100.7" {
		t.Fatalf("trusted forwarded address = %q", got)
	}
}

func guestDialOptions(token string) *websocket.DialOptions {
	header := http.Header{}
	header.Add("Cookie", (&http.Cookie{Name: SessionCookieName, Value: token}).String())
	return &websocket.DialOptions{HTTPHeader: header}
}

func readUntilType(t *testing.T, ctx context.Context, connection *websocket.Conn, expected string) json.RawMessage {
	t.Helper()
	for {
		var raw json.RawMessage
		if err := wsjson.Read(ctx, connection, &raw); err != nil {
			t.Fatalf("read %s: %v", expected, err)
		}
		var envelope struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("decode envelope: %v", err)
		}
		if envelope.Type == expected {
			return raw
		}
	}
}
