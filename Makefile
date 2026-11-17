.PHONY: all build build-go build-web dev-web test pipeline-import pipeline-snapshot pipeline-all pipeline-anaf clean

all: build

# Build everything (Go binaries + React production bundle)
build: build-go build-web

# Build the pipeline
build-go:
	@mkdir -p bin
	cd backend && go build -o ../bin/pipeline ./cmd/pipeline
	@echo "✅ Built bin/pipeline"

# Build React production bundle
build-web:
	npm --prefix web run build
	@echo "✅ Built web/dist"

# Start the Vite React development server
dev-web:
	npm --prefix web run dev

# Run the Go tests
test:
	cd backend && go test ./...

# Pipeline Commands (add flags with ARGS, e.g. make pipeline-import ARGS=-dry-run)
pipeline-import: build-go
	./bin/pipeline import $(ARGS)

pipeline-snapshot: build-go
	./bin/pipeline snapshot $(ARGS)

pipeline-all: build-go
	./bin/pipeline all $(ARGS)

# Ask ANAF's taxpayer service about the companies, into data/anaf (nearly three hours the
# first time; resumable, and it touches nothing but the cache)
pipeline-anaf: build-go
	./bin/pipeline anaf $(ARGS)

clean:
	rm -rf bin web/dist
