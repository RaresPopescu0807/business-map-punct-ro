.PHONY: all build build-go build-web run-server dev-web pipeline-boundaries pipeline-geocode pipeline-snapshot pipeline-ingest pipeline-all clean

all: build

# Build everything (Go binaries + React production bundle)
build: build-go build-web

# Build Go binaries
build-go:
	@mkdir -p bin
	cd backend && go build -o ../bin/pipeline ./cmd/pipeline
	cd backend && go build -o ../bin/server ./cmd/server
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

# Pipeline Commands
pipeline-boundaries: build-go
	./bin/pipeline -action=boundaries

pipeline-geocode: build-go
	./bin/pipeline -action=geocode

pipeline-snapshot: build-go
	./bin/pipeline -action=snapshot

pipeline-ingest: build-go
	./bin/pipeline -action=ingest

pipeline-all: build-go
	./bin/pipeline -action=all

clean:
	rm -rf bin web/dist
