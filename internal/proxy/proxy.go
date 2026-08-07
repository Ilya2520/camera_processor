package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

func New(target *url.URL, log *slog.Logger) *httputil.ReverseProxy {
	p := httputil.NewSingleHostReverseProxy(target)

	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Error("не удалось проксировать запрос", "path", r.URL.Path, "error", err)
		http.Error(w, "stream unavailable", http.StatusBadGateway)
	}

	p.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Access-Control-Allow-Origin")
		resp.Header.Del("Access-Control-Allow-Methods")
		resp.Header.Del("Access-Control-Allow-Headers")
		resp.Header.Del("Access-Control-Allow-Credentials")
		resp.Header.Del("Access-Control-Expose-Headers")

		if loc := resp.Header.Get("Location"); loc != "" {
			prefix := resp.Request.Header.Get("X-Original-Prefix")
			streamID := resp.Request.Header.Get("X-Stream-Id")
			if prefix != "" && strings.HasPrefix(loc, "/") {
				newLoc := prefix + strings.TrimPrefix(loc, "/"+streamID)
				resp.Header.Set("Location", newLoc)
				log.Debug("переписан Location редиректа", "from", loc, "to", newLoc)
			}
		}

		if resp.StatusCode >= 400 {
			log.Warn("MediaMTX вернула ошибку", "status", resp.StatusCode, "path", resp.Request.URL.Path)
		}
		return nil
	}

	return p
}
