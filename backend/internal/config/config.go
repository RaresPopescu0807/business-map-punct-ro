package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL        string
	SupabaseURL        string
	SupabaseAnonKey    string
	SupabaseServiceKey string
	ONRCPath           string
	FinancialsDir      string
	LocalitatiPath     string
	Port               string
	Environment        string
}

func LoadConfig() *Config {
	// Attempt to load .env from current dir or parent directories
	for _, envPath := range []string{".env", "../.env", "../../.env", "../../../.env"} {
		if _, err := os.Stat(envPath); err == nil {
			_ = godotenv.Load(envPath)
			break
		}
	}

	cfg := &Config{
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		SupabaseURL:        os.Getenv("SUPABASE_URL"),
		SupabaseAnonKey:    os.Getenv("SUPABASE_ANON_KEY"),
		SupabaseServiceKey: os.Getenv("SUPABASE_SERVICE_ROLE_KEY"),
		ONRCPath:           resolvePath(getEnvOrDefault("ONRC_PATH", "data/raw_data/09_2026/od_firme.csv")),
		FinancialsDir:      resolvePath(getEnvOrDefault("FINANCIALS_DIR", "data/raw_data/financials")),
		LocalitatiPath:     resolvePath(getEnvOrDefault("LOCALITATI_PATH", "data/localitati.csv")),
		Port:               getEnvOrDefault("PORT", "8080"),
		Environment:        getEnvOrDefault("ENVIRONMENT", "development"),
	}

	return cfg
}

func resolvePath(path string) string {
	candidates := []string{
		path,
		filepath.Join("..", path),
		filepath.Join("../..", path),
		filepath.Join("../../..", path),
	}
	for _, cand := range candidates {
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return path
}

func getEnvOrDefault(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
