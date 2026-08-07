package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

type StreamClaims struct {
	UserID    string   `json:"user_id"`
	ObjectID  string   `json:"object_id"`
	StreamIDs []string `json:"stream_ids"`
	jwt.RegisteredClaims
}

type createSessionRequest struct {
	Token string `json:"token"`
}

type streamLink struct {
	StreamID string `json:"stream_id"`
	URL      string `json:"url"`
}

type createSessionResponse struct {
	SessionID         string       `json:"session_id"`
	ExpiresIn         int          `json:"expires_in"`
	HeartbeatInterval int          `json:"heartbeat_interval"`
	Streams           []streamLink `json:"streams"`
}

func (s *Server) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req createSessionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if req.Token == "" {
		http.Error(w, "missing token", http.StatusUnauthorized)
		return
	}

	claims := &StreamClaims{}
	token, err := jwt.ParseWithClaims(req.Token, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return s.JWTSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))

	if err != nil || !token.Valid {
		http.Error(w, "invalid token", http.StatusForbidden)
		return
	}
	if len(claims.StreamIDs) == 0 {
		http.Error(w, "token grants no streams", http.StatusForbidden)
		return
	}

	sess, err := s.Store.Create(claims.UserID, claims.ObjectID, claims.StreamIDs, s.SessionTTL)
	if err != nil {
		s.Log.Error("не удалось создать сессию", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	links := make([]streamLink, 0, len(sess.StreamIDs))
	for _, sid := range sess.StreamIDs {
		links = append(links, streamLink{
			StreamID: sid,
			URL:      s.PublicBase + "/hls/" + sess.ID + "/" + sid + "/index.m3u8",
		})
	}

	s.Log.Info("сессия открыта",
		"session_id", sess.ID, "user_id", sess.UserID, "object_id", sess.ObjectID, "streams", len(sess.StreamIDs))

	writeJSON(w, http.StatusOK, createSessionResponse{
		SessionID:         sess.ID,
		ExpiresIn:         int(s.SessionTTL.Seconds()),
		HeartbeatInterval: 30,
		Streams:           links,
	})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sid := r.URL.Query().Get("session")
	if sid == "" {
		http.Error(w, "missing session", http.StatusBadRequest)
		return
	}
	if _, err := s.Store.Touch(sid, s.SessionTTL); err != nil {
		http.Error(w, "session expired", http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"expires_in": int(s.SessionTTL.Seconds())})
}

func (s *Server) handleClose(w http.ResponseWriter, r *http.Request) {
	sid := r.URL.Query().Get("session")
	if sid != "" {
		s.Store.Delete(sid)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleHLS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/hls/")
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}
	sessionID, streamID, resource := parts[0], parts[1], parts[2]

	if strings.Contains(resource, "..") {
		http.Error(w, "bad path", http.StatusBadRequest)
		return
	}

	sess, err := s.Store.Get(sessionID)
	if err != nil {
		http.Error(w, "session expired", http.StatusUnauthorized)
		return
	}
	if !sess.Allows(streamID) {
		http.Error(w, "stream not allowed in this session", http.StatusForbidden)
		return
	}

	if strings.HasSuffix(resource, ".m3u8") {
		_, _ = s.Store.Touch(sessionID, s.SessionTTL)
	}

	r2 := r.Clone(r.Context())
	r2.URL.Path = "/" + streamID + "/" + resource
	r2.URL.RawQuery = r.URL.RawQuery

	r2.Header.Set("X-Original-Prefix", "/hls/"+sessionID+"/"+streamID)
	r2.Header.Set("X-Stream-Id", streamID)

	s.Log.Debug("проксируем HLS-запрос", "session_id", sessionID, "stream_id", streamID, "resource", resource)

	s.Proxy.ServeHTTP(w, r2)
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte("ok"))
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
