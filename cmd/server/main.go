package main

import (
	"compress/gzip"
	"context"
	"flag"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/nstranquist/hearthlight/internal/game"
)

func main() {
	address := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataPath := flag.String("data", "data/world.json", "persistent world snapshot path")
	distPath := flag.String("dist", "dist", "built client directory")
	devMode := flag.Bool("dev", false, "serve APIs only; use the Vite development server for the client")
	maxConnections := flag.Int("max-connections", 128, "maximum simultaneous town connections")
	maxProfiles := flag.Int("max-profiles", 10_000, "maximum persisted guest profiles")
	newProfilesPerHour := flag.Int("new-profiles-per-hour", 12, "maximum new guest profiles per source address per hour")
	profileRetention := flag.Duration("profile-retention", 90*24*time.Hour, "delete inactive guest profiles after this duration; zero disables pruning")
	secureCookies := flag.Bool("secure-cookies", false, "mark guest cookies Secure when TLS terminates at a reverse proxy")
	trustProxyHeaders := flag.Bool("trust-proxy-headers", false, "trust X-Forwarded-For from a controlled reverse proxy")
	originPatterns := flag.String("origin-patterns", "localhost:*,127.0.0.1:*,[::1]:*", "comma-separated WebSocket Origin host patterns")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	world, err := game.NewWorld(&game.JSONStore{Path: *dataPath})
	if err != nil {
		logger.Error("world initialization failed", "error", err)
		os.Exit(1)
	}
	room := game.NewRoomWithOptions(world, logger, game.RoomOptions{
		MaxConnections: *maxConnections, MaxProfiles: *maxProfiles, NewProfilesPerHour: *newProfilesPerHour,
		ProfileRetention: *profileRetention, TrustProxyHeaders: *trustProxyHeaders,
		OriginPatterns: splitNonEmpty(*originPatterns),
	})
	room.Start()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(response http.ResponseWriter, _ *http.Request) {
		game.WriteJSON(response, http.StatusOK, world.Stats())
	})
	mux.HandleFunc("GET /api/world", func(response http.ResponseWriter, _ *http.Request) {
		game.WriteJSON(response, http.StatusOK, world.Snapshot(time.Now()))
	})
	mux.HandleFunc("GET /api/session", func(response http.ResponseWriter, request *http.Request) {
		if err := game.EnsureSession(response, request, *secureCookies); err != nil {
			logger.Error("session initialization failed", "error", err)
			http.Error(response, "session initialization failed", http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("GET /ws", room.ServeWS)
	if *devMode {
		mux.HandleFunc("GET /", func(response http.ResponseWriter, _ *http.Request) {
			game.WriteJSON(response, http.StatusOK, map[string]any{"ok": true, "mode": "development", "client": "http://127.0.0.1:4173"})
		})
	} else {
		mux.Handle("GET /", gzipHandler(spaHandler(*distPath)))
	}

	server := &http.Server{
		Addr:              *address,
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       65 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	go func() {
		logger.Info("Hearthlight town online", "address", "http://"+*address, "dev", *devMode)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	logger.Info("Hearthlight town shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
	room.Stop()
}

func splitNonEmpty(value string) []string {
	items := make([]string, 0, 4)
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws: wss:; img-src 'self' data: blob:; script-src 'self'; style-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		response.Header().Set("X-Content-Type-Options", "nosniff")
		response.Header().Set("Referrer-Policy", "no-referrer")
		response.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		response.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(response, request)
	})
}

var hashedAssetName = regexp.MustCompile(`-[a-zA-Z0-9_-]{8,}\.[a-zA-Z0-9]+$`)

func spaHandler(directory string) http.Handler {
	files := http.Dir(directory)
	fileServer := http.FileServer(files)
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		path := filepath.Clean(request.URL.Path)
		if path == "." || path == "/" {
			path = "/index.html"
		}
		file, err := files.Open(path)
		if err == nil {
			stat, statErr := file.Stat()
			_ = file.Close()
			if statErr == nil && !stat.IsDir() {
				if strings.HasPrefix(path, "/assets/") {
					if hashedAssetName.MatchString(filepath.Base(path)) {
						response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					} else {
						response.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")
					}
				}
				fileServer.ServeHTTP(response, request)
				return
			}
		}
		// Browser routes use extensionless paths. A missing URL that looks like a
		// file is an asset miss, not an SPA navigation, and must remain a 404.
		if filepath.Ext(path) != "" {
			http.NotFound(response, request)
			return
		}
		index, indexErr := fs.ReadFile(os.DirFS(directory), "index.html")
		if indexErr != nil {
			http.Error(response, "client build missing; run npm run build", http.StatusServiceUnavailable)
			return
		}
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = response.Write(index)
	})
}

var gzipWriters = sync.Pool{New: func() any {
	writer, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
	return writer
}}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer *gzip.Writer
}

func (writer gzipResponseWriter) WriteHeader(status int) {
	writer.Header().Del("Content-Length")
	writer.ResponseWriter.WriteHeader(status)
}

func (writer gzipResponseWriter) Write(data []byte) (int, error) {
	writer.Header().Del("Content-Length")
	return writer.writer.Write(data)
}

func gzipHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Add("Vary", "Accept-Encoding")
		if request.Method == http.MethodHead || !strings.Contains(request.Header.Get("Accept-Encoding"), "gzip") || request.Header.Get("Range") != "" {
			next.ServeHTTP(response, request)
			return
		}
		response.Header().Set("Content-Encoding", "gzip")
		writer := gzipWriters.Get().(*gzip.Writer)
		writer.Reset(response)
		defer func() {
			_ = writer.Close()
			gzipWriters.Put(writer)
		}()
		next.ServeHTTP(gzipResponseWriter{ResponseWriter: response, writer: writer}, request)
	})
}
