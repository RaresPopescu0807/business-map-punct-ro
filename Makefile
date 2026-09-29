.PHONY: all build build-go build-web run-server run-pipeline dev-web clean

all: build

# Build everything (Go binaries + React production bundle)
build: build-go build-web

# Build Go binaries
build-go:
	@mkdir -p bin
	go build -o bin/pipeline cmd/pipeline/main.go
	go build -o bin/server cmd/server/main.go
	@echo "✅ Built bin/pipeline and bin/server"

# Build React production bundle
build-web:
	npm --prefix web run build
	@echo "✅ Built web/dist"

# Start the Go API server
run-server: build-go
	./bin/server

# Start the Vite React development server
dev-web:
	npm --prefix web run dev

# Run data ingestion pipeline into Supabase
run-pipeline: build-go
	./bin/pipeline

# Run pipeline in dry-run mode (test without writing to DB)
run-pipeline-dry: build-go
	./bin/pipeline --dry-run --limit 50000

clean:
	rm -rf bin web/dist
