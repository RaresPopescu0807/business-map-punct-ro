.PHONY: all build build-go build-web dev-web test pipeline-import pipeline-snapshot pipeline-all pipeline-anaf anaf-ask overture clean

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

# Queue each company in its consumer Neon project (shard), which asks ANAF about it every hour
pipeline-anaf: build-go
	./bin/pipeline anaf $(ARGS)

# Start one shard's ask-anaf run now, besides its hourly one, which asks ANAF until its queue is
# empty or 13 minutes pass: make anaf-ask SHARD=2. Reads ASK_ANAF_KEY and ASK_ANAF_URL_<shard>
# from the root .env. ANAF allows one request a second, and the shards run at :00, :15 and :30:
# start it between :45 and :59, or while the schedules have nothing to ask.
anaf-ask:
	@case "$(SHARD)" in 1|2|3) ;; *) echo "usage: make anaf-ask SHARD=1|2|3"; exit 2;; esac
	@env_value() { grep -E "^$$1=" .env | tail -1 | cut -d= -f2- | tr -d "\"'"; }; \
	url=$$(env_value ASK_ANAF_URL_$(SHARD)); key=$$(env_value ASK_ANAF_KEY); \
	if [ -z "$$url" ] || [ -z "$$key" ]; then echo "set ASK_ANAF_KEY and ASK_ANAF_URL_$(SHARD) in .env"; exit 2; fi; \
	echo "shard $(SHARD): asking ANAF for up to 13 minutes..."; \
	printf 'Authorization: Bearer %s\n' "$$key" | curl -fsS --max-time 900 -X POST -H @- "$$url" && echo

# Download Overture Maps' places in Romania, which the import moves companies to (needs the DuckDB CLI)
OVERTURE_RELEASE ?= 2026-11-18.0
overture:
	duckdb -cmd "SET VARIABLE release = '$(OVERTURE_RELEASE)'" < backend/internal/pipeline/overture/places.sql > data/overture_places.csv.tmp
	mv data/overture_places.csv.tmp data/overture_places.csv

clean:
	rm -rf bin web/dist
