package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL         string
	ConsumerDatabaseURL string // DATABASE_URL_CONSUMER: the project that asks ANAF and keeps its answers

	// Supabase project the snapshot is uploaded to (Storage); without a secret key the
	// snapshot is only written to SnapshotPath.
	SupabaseURL       string
	SupabaseSecretKey string // SUPABASE_SECRET_KEY, or the legacy SUPABASE_SERVICE_ROLE_KEY

	// Pipeline inputs.
	ONRCPath      string // ONRC register export, od_firme.csv
	FinancialsDir string // ANAF financial statements, *AN<year>.txt
	OSMPath       string // OpenStreetMap extract of Romania, .osm.pbf

	// Pipeline outputs.
	SnapshotPath      string // map snapshot, also uploaded to Supabase Storage
	GeocodeReportPath string // per-company geocoding report
}

// LoadConfig reads the configuration from the environment, after loading the nearest .env
// file (see resolvePath for where it is looked for).
func LoadConfig() *Config {
	if envFileDirectory, ok := findUp(".env"); ok {
		_ = godotenv.Load(filepath.Join(envFileDirectory, ".env"))
	}

	return &Config{
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		ConsumerDatabaseURL: os.Getenv("DATABASE_URL_CONSUMER"),
		SupabaseURL:         os.Getenv("SUPABASE_URL"),
		SupabaseSecretKey:   getEnvOrDefault("SUPABASE_SECRET_KEY", os.Getenv("SUPABASE_SERVICE_ROLE_KEY")),
		ONRCPath:            pathFromEnv("ONRC_PATH", "data/raw_data/09_2026/od_firme.csv"),
		FinancialsDir:       pathFromEnv("FINANCIALS_DIR", "data/raw_data/financials"),
		OSMPath:             pathFromEnv("OSM_PATH", "data/romania-latest.osm.pbf"),
		SnapshotPath:        pathFromEnv("SNAPSHOT_PATH", "data/snapshot.json.gz"),
		GeocodeReportPath:   pathFromEnv("GEOCODE_REPORT_PATH", "data/geocode_report.csv"),
	}
}

func getEnvOrDefault(envName, defaultValue string) string {
	if envValue := os.Getenv(envName); envValue != "" {
		return envValue
	}
	return defaultValue
}

// pathFromEnv returns the resolved path in the environment variable envName, or defaultPath.
func pathFromEnv(envName, defaultPath string) string {
	return resolvePath(getEnvOrDefault(envName, defaultPath))
}

// resolvePath finds a repository-relative path when the binary runs from the repository
// root or from a directory below it (backend/, a package directory in tests). A path that
// does not exist yet, such as an output file, resolves next to the nearest existing
// parent directory.
func resolvePath(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if pathDirectory, ok := findUp(path); ok {
		return filepath.Join(pathDirectory, path)
	}
	if parentDirectory, ok := findUp(filepath.Dir(path)); ok {
		return filepath.Join(parentDirectory, path)
	}
	return path
}

// findUp returns the nearest of the working directory and its first four ancestors
// ("." to "../../../..") in which path exists.
func findUp(path string) (string, bool) {
	for _, candidateDirectory := range []string{".", "..", "../..", "../../..", "../../../.."} {
		if _, err := os.Stat(filepath.Join(candidateDirectory, path)); err == nil {
			return candidateDirectory, true
		}
	}
	return "", false
}
