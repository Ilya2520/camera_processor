package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	JWTSecret      []byte
	MediaMTXURL    *url.URL
	PublicBaseURL  string
	ListenAddr     string
	AppEnv         string
	AllowedOrigins []string
}

func Load() (*Config, error) {
	secret, err := requireEnv("STREAM_JWT_SECRET")
	if err != nil {
		return nil, err
	}

	publicBase, err := requireEnv("PUBLIC_BASE_URL")
	if err != nil {
		return nil, err
	}

	mediaMTXRaw, err := requireEnv("MEDIAMTX_URL")
	if err != nil {
		return nil, err
	}
	mediaMTX, err := url.Parse(mediaMTXRaw)
	if err != nil {
		return nil, fmt.Errorf("некорректный MEDIAMTX_URL: %w", err)
	}

	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}
	if appEnv != "development" && appEnv != "production" {
		return nil, fmt.Errorf("APP_ENV должен быть development или production, получено %q", appEnv)
	}

	var allowedOrigins []string
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowedOrigins = append(allowedOrigins, o)
		}
	}
	if appEnv == "production" && len(allowedOrigins) == 0 {
		return nil, fmt.Errorf("ALLOWED_ORIGINS обязателен при APP_ENV=production")
	}

	return &Config{
		JWTSecret:      []byte(secret),
		MediaMTXURL:    mediaMTX,
		PublicBaseURL:  strings.TrimSuffix(publicBase, "/"),
		ListenAddr:     addr,
		AppEnv:         appEnv,
		AllowedOrigins: allowedOrigins,
	}, nil
}

func requireEnv(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", fmt.Errorf("переменная окружения %s не задана", key)
	}
	return v, nil
}
