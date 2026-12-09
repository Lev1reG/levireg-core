package config

import (
	"os"
	"strings"
)

type Config struct {
	Port        string
	IsProd      bool
	DatabaseURL string
	// AllowedOrigins may call the API from a browser with the Session cookie.
	AllowedOrigins []string
	// NetlifyBuildHookURL rebuilds the static site on Publish. It is a secret; empty disables Publish.
	NetlifyBuildHookURL string
}

func Load() Config {
	return Config{
		Port:   env("PORT", "8021"),
		IsProd: env("APP_ENV", "development") == "production",
		// Default matches the Postgres service in compose.yaml.
		DatabaseURL:         env("DATABASE_URL", "postgres://levireg:levireg@localhost:5432/levireg?sslmode=disable"),
		AllowedOrigins:      strings.FieldsFunc(os.Getenv("ALLOWED_ORIGINS"), func(r rune) bool { return r == ',' || r == ' ' }),
		NetlifyBuildHookURL: os.Getenv("NETLIFY_BUILD_HOOK_URL"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
