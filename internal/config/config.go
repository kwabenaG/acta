package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL    string
	HTTPAddr       string
	HubSpotBaseURL string
}

func Load() Config {
	_ = godotenv.Load()
	return Config{
		DatabaseURL:    getenv("DATABASE_URL", "postgres://localhost:5432/agentexec?sslmode=disable"),
		HTTPAddr:       getenv("HTTP_ADDR", ":8080"),
		HubSpotBaseURL: getenv("HUBSPOT_BASE_URL", "https://api.hubapi.com"),
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
