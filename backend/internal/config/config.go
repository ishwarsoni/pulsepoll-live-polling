// Package config loads runtime configuration from environment variables.
// Nothing secret is hard-coded: production values come from the host's
// environment (see .env.example).
package config

import (
	"log"
	"os"
	"strings"
)

type Config struct {
	Port           string
	MongoURI       string
	MongoDB        string
	RedisURL       string
	JWTSecret      string
	FrontendOrigin string // comma-separated list of allowed CORS origins
	Production     bool
}

func Load() Config {
	cfg := Config{
		Port:           envOr("PORT", "8080"),
		MongoURI:       envOr("MONGODB_URI", "mongodb://localhost:27017"),
		MongoDB:        envOr("MONGODB_DB", "pulsepoll"),
		RedisURL:       envOr("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		FrontendOrigin: envOr("FRONTEND_ORIGIN", "http://localhost:5173"),
		Production:     strings.EqualFold(os.Getenv("APP_ENV"), "production"),
	}
	if cfg.JWTSecret == "" {
		if cfg.Production {
			log.Fatal("JWT_SECRET must be set in production")
		}
		// Local development only, so the project runs out of the box.
		log.Println("WARNING: JWT_SECRET not set, using an insecure development secret")
		cfg.JWTSecret = "dev-only-secret-change-me"
	}
	return cfg
}

// AllowedOrigins splits FRONTEND_ORIGIN into individual origins.
func (c Config) AllowedOrigins() []string {
	parts := strings.Split(c.FrontendOrigin, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			origins = append(origins, p)
		}
	}
	return origins
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
