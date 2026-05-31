BINARY   := tweetcli
BUILD_DIR := ./bin
MAIN     := ./cmd/tweetcli

.PHONY: all build run-migrate run-load run-query run-delete tidy lint test clean docker-up docker-down vault-seed help

## Default target
all: build

## Build the binary
build:
	@echo "→ Building $(BINARY)..."
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BINARY) $(MAIN)
	@echo "✓ Binary at $(BUILD_DIR)/$(BINARY)"

## Download and tidy Go modules
tidy:
	go mod tidy

## Run all tests
test:
	go test -v -race ./...

## Lint (requires golangci-lint)
lint:
	golangci-lint run ./...

## Apply database migrations
run-migrate: build
	$(BUILD_DIR)/$(BINARY) migrate

## Load the sample test data
run-load: build
	$(BUILD_DIR)/$(BINARY) load --file ./testdata/tweets.json

## Example query by text
run-query: build
	$(BUILD_DIR)/$(BINARY) query --text "golang"

## Example delete (replace with a real tweet ID)
run-delete: build
	$(BUILD_DIR)/$(BINARY) delete --id 1612345678901234001

## Start all Docker services (PostgreSQL, Valkey, Vault)
docker-up:
	docker compose up -d
	@echo "Waiting for services to be healthy..."
	@sleep 5

## Stop and remove Docker services
docker-down:
	docker compose down

## Seed the Vault dev server with Twitter credentials (requires VAULT_TOKEN=dev-root-token)
vault-seed:
	@echo "Seeding Vault with Twitter credentials..."
	VAULT_ADDR=http://127.0.0.1:8200 VAULT_TOKEN=dev-root-token \
	vault kv put secret/twitter \
	  api_key="YOUR_API_KEY" \
	  api_secret="YOUR_API_SECRET" \
	  access_token="YOUR_ACCESS_TOKEN" \
	  access_token_secret="YOUR_ACCESS_TOKEN_SECRET"
	@echo "✓ Vault seeded."

## Full local setup: start Docker → seed Vault → migrate → load sample data
setup: docker-up vault-seed run-migrate run-load
	@echo "✓ Setup complete. Run 'make run-query' to test."

## Remove built binary
clean:
	rm -rf $(BUILD_DIR)

## Show this help
help:
	@echo ""
	@echo "tweetcli Makefile targets:"
	@echo ""
	@grep -E '^## ' Makefile | sed 's/## /  /'
	@echo ""
