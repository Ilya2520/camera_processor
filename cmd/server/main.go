package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"stream-proxy/internal/config"
	"stream-proxy/internal/httpapi"
	"stream-proxy/internal/proxy"
	"stream-proxy/internal/session"
)

const (
	sessionTTL      = 90 * time.Second
	cleanupInterval = 30 * time.Second
	shutdownTimeout = 10 * time.Second
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("некорректная конфигурация", "error", err)
		os.Exit(1)
	}

	store := session.NewMemoryStore(cleanupInterval)
	defer store.Close()

	httpServer := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: (&httpapi.Server{
			JWTSecret:      cfg.JWTSecret,
			PublicBase:     cfg.PublicBaseURL,
			SessionTTL:     sessionTTL,
			Store:          store,
			Proxy:          proxy.New(cfg.MediaMTXURL, log),
			Log:            log,
			AllowedOrigins: cfg.AllowedOrigins,
		}).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("stream-proxy запущен", "addr", cfg.ListenAddr, "mediamtx", cfg.MediaMTXURL.String())
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("сервер аварийно остановился", "error", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	log.Info("получен сигнал остановки, завершаем активные запросы")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Error("не удалось корректно остановиться", "error", err)
	}
}
