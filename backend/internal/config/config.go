package config

import (
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL          string // DATABASE_URL_UNPOOLED of neon/.env: the map project
	CompaniesDatabaseURL string // DATABASE_URL_COMPANIES: the project with the companies table
	// DATABASE_URL_CONSUMER_1 to _3: the consumer projects (shards) that ask ANAF and keep its
	// answers; a company's is the (cui % 3 + 1)th.
	ConsumerDatabaseURLs []string

	// Neon's S3-compatible object storage, from neon/.env; without a key the snapshot is
	// only written to SnapshotPath.
	S3Endpoint        string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string

	// Pipeline inputs.
	ONRCPath      string // ONRC register export, od_firme.csv
	ONRCDumpsDir  string // the register's yearly dumps, one directory per past year
	FinancialsDir string // ANAF financial statements, *AN<year>.txt
	OSMPath       string // OpenStreetMap extract of Romania, .osm.pbf
	OverturePath  string // Overture Maps places of Romania, from `make overture`
	FirstYear     int16  // FIRST_YEAR: the first year the map shows, 0 for only the latest

	// Pipeline outputs.
	SnapshotPath      string // map snapshot, also uploaded to storage
	GeocodeReportPath string // per-company geocoding report
}

// LoadConfig reads the configuration from the environment, after loading the nearest .env
// and neon/.env files (see resolvePath for where they are looked for). A variable already
// set is never replaced.
func LoadConfig() *Config {
	loadEnvFile(".env")
	loadEnvFile("neon/.env")
	firstYear, err := strconv.Atoi(getEnvOrDefault("FIRST_YEAR", "2021"))
	if err != nil {
		panic("FIRST_YEAR: " + err.Error())
	}

	return &Config{
		// The direct connection: the pipeline sets session settings, which Neon's pooler drops.
		DatabaseURL:          os.Getenv("DATABASE_URL_UNPOOLED"),
		CompaniesDatabaseURL: os.Getenv("DATABASE_URL_COMPANIES"),
		ConsumerDatabaseURLs: []string{
			os.Getenv("DATABASE_URL_CONSUMER_1"), os.Getenv("DATABASE_URL_CONSUMER_2"), os.Getenv("DATABASE_URL_CONSUMER_3"),
		},
		S3Endpoint:        os.Getenv("AWS_ENDPOINT_URL_S3"),
		S3Region:          os.Getenv("AWS_REGION"),
		S3AccessKeyID:     os.Getenv("AWS_ACCESS_KEY_ID"),
		S3SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
		ONRCPath:          pathFromEnv("ONRC_PATH", "data/raw_data/11_2026/od_firme.csv"),
		ONRCDumpsDir:      pathFromEnv("ONRC_DUMPS_DIR", "data/raw_data/onrc"),
		FirstYear:         int16(firstYear),
		FinancialsDir:     pathFromEnv("FINANCIALS_DIR", "data/raw_data/financials"),
		OSMPath:           pathFromEnv("OSM_PATH", "data/romania-latest.osm.pbf"),
		OverturePath:      pathFromEnv("OVERTURE_PATH", "data/overture_places.csv"),
		SnapshotPath:      pathFromEnv("SNAPSHOT_PATH", "data/snapshot.json.gz"),
		GeocodeReportPath: pathFromEnv("GEOCODE_REPORT_PATH", "data/geocode_report.csv"),
	}
}

// loadEnvFile loads the nearest envFile (a path such as "neon/.env"), if there is one.
func loadEnvFile(envFile string) {
	if envFileDirectory, ok := findUp(envFile); ok {
		_ = godotenv.Load(filepath.Join(envFileDirectory, envFile))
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
