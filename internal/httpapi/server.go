package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"time"

	"stream-proxy/internal/session"
)

type Server struct {
	JWTSecret      []byte
	PublicBase     string
	SessionTTL     time.Duration
	Store          session.Store
	Proxy          *httputil.ReverseProxy
	Log            *slog.Logger
	AllowedOrigins []string
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/stream/session", withCORS(s.AllowedOrigins, s.handleCreateSession))
	mux.HandleFunc("/stream/heartbeat", withCORS(s.AllowedOrigins, s.handleHeartbeat))
	mux.HandleFunc("/stream/close", withCORS(s.AllowedOrigins, s.handleClose))
	mux.HandleFunc("/hls/", withCORS(s.AllowedOrigins, s.handleHLS))
	mux.HandleFunc("/healthz", handleHealthz)

	return mux
}
