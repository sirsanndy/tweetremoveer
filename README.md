# Tweet Archive Manager (`tweetcli`)

A **clean-architecture Go CLI** for managing a Twitter/X tweet archive: load from the standard Twitter data export, query with rich filters, and delete tweets via the Twitter API using a robust event-driven workflow.

---

## Architecture

```
tweet-archive/
├── cmd/tweetcli/           ← Frameworks & Drivers: CLI entrypoint (Cobra)
│   ├── main.go
│   └── cmd/
│       ├── root.go         ← logger + config bootstrap
│       ├── migrate.go      ← tweetcli migrate
│       ├── load.go         ← tweetcli load
│       ├── query.go        ← tweetcli query
│       └── delete.go       ← tweetcli delete
│
├── internal/
│   ├── entity/             ← Entities (innermost layer)
│   │   ├── tweet.go
│   │   └── audit_log.go
│   │
│   ├── usecase/            ← Use Cases + Port Interfaces
│   │   ├── ports.go        ← all interface definitions
│   │   ├── loader/
│   │   ├── query/
│   │   ├── deletion/       ← event-driven workflow
│   │   └── audit/
│   │
│   ├── adapter/            ← Interface Adapters
│   │   ├── archive/        ← Twitter ZIP / tweet.js / JSON loader
│   │   ├── repository/     ← PostgreSQL repositories
│   │   ├── broker/         ← Valkey pub/sub
│   │   ├── twitter/        ← Twitter API v2 client (OAuth 1.0a)
│   │   └── vault/          ← HashiCorp Vault KV v2
│   │
│   └── infra/              ← Frameworks & Drivers
│       ├── database/       ← connection + embedded migrations
│       ├── logger/         ← zap structured logger
│       └── config/         ← environment variable loader
│
├── migrations/             ← embedded SQL (via go:embed)
├── testdata/tweets.json    ← sample archive for local testing
├── docker-compose.yml
├── .env.example
└── Makefile
```

---

## Prerequisites

| Tool | Version |
|---|---|
| Go | ≥ 1.22 |
| Docker & Docker Compose | any recent |
| `vault` CLI | optional, for seeding secrets |

---

## Quick Start

### 1. Start infrastructure

```bash
docker compose up -d
```

This starts PostgreSQL 16, Valkey 7, and a Vault dev server.

### 2. Copy and configure environment

```bash
cp .env.example .env
# Edit .env with your actual DB/Vault/Valkey settings
```

### 3. Seed Vault with Twitter credentials

```powershell
$env:VAULT_ADDR = "http://127.0.0.1:8200"
$env:VAULT_TOKEN = "dev-root-token"

vault kv put secret/twitter `
  api_key="YOUR_API_KEY" `
  api_secret="YOUR_API_SECRET" `
  access_token="YOUR_ACCESS_TOKEN" `
  access_token_secret="YOUR_ACCESS_TOKEN_SECRET"
```

### 4. Build

```bash
go build -o ./bin/tweetcli ./cmd/tweetcli
```

### 5. Apply migrations

```bash
./bin/tweetcli migrate
```

### 6. Load your archive

```bash
# Twitter ZIP export
./bin/tweetcli load --input ./twitter-2024-01-01-archive.zip

# Extracted tweet.js
./bin/tweetcli load --input ./data/tweet.js

# Plain JSON (e.g., testdata)
./bin/tweetcli load --input ./testdata/tweets.json
```

---

## CLI Reference

### `tweetcli migrate`

Apply all pending database schema migrations.

```bash
DB_DSN="postgres://..." tweetcli migrate
```

---

### `tweetcli load`

```
Flags:
  -i, --input string    Path to archive file (ZIP, tweet.js, or tweets.json)
  -o, --output string   Path to save parsed tweets as a JSON file (optional)
```

```bash
# Load archive into DB
tweetcli load --input ./twitter-archive.zip

# Load archive into DB and save parsed data to output file
tweetcli load -i ./twitter-archive.zip -o ./parsed.json
```

---

### `tweetcli query`

Provide **exactly one** of `--date`, `--year`, or `--text` (`-t`). Only non-deleted tweets (`deleted_flag = false`) are returned.

```
Flags:
      --date string     Filter by exact date (yyyymmdd, e.g. 20231215)
      --year int        Filter by calendar year (e.g. 2022)
  -t, --text string     Filter by text substring (case-insensitive)
  -o, --output string   Save results to a JSON file
      --json            Print results as JSON to stdout
```

```bash
tweetcli query --date 20230108
tweetcli query --year 2022
tweetcli query -t "golang" --json
tweetcli query -t "hello" -o results.json
```

---

### `tweetcli delete`

Triggers the event-driven deletion workflow. You can specify exact IDs or query filters to search matching database records to delete.

```
Flags:
      --id stringArray   Tweet ID to delete (repeatable)
      --year int         Delete all tweets from this year (e.g. 2022)
      --date string      Delete all tweets from this date (yyyymmdd, e.g. 20221215)
  -t, --text string      Delete tweets matching text substring
  -q, --query string     Retrieve tweets by this text query from DB for deletion
```

```bash
# Delete specific IDs
tweetcli delete --id 1612345678901234001
tweetcli delete --id 111 --id 222 --id 333

# Delete by filters or text query (retrieves matches from DB and deletes them sequentially)
tweetcli delete --year 2022
tweetcli delete --date 20221215
tweetcli delete -t "bad text"
tweetcli delete -q "golang"
```

**Deletion Workflow (per retrieved tweet, executed sequentially in a loop):**

```
For each matching tweet ID:
  CLI → publish event to "tweet:delete" channel
          ↓
    [delete subscriber]
      ↓ Call Twitter API DELETE /2/tweets/{id}
      ↓ success → publish event to "tweet:update" channel
      ↓ failure → insert audit_log with error details
          ↓
    [update subscriber]
      → UPDATE tweets SET deleted_flag = true
```

---

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `DB_DSN` | _(required)_ | PostgreSQL connection string |
| `VALKEY_ADDR` | `localhost:6379` | Valkey/Redis address |
| `VAULT_ADDR` | `http://127.0.0.1:8200` | HashiCorp Vault server URL |
| `VAULT_TOKEN` | _(required for delete)_ | Vault auth token |
| `VAULT_SECRET_PATH` | `secret/twitter` | KV v2 secret path (mount/key) |
| `LOG_LEVEL` | `info` | Log level: `debug\|info\|warn\|error` |
| `LOG_DIR` | `logs` | Directory for rotating daily log files |
| `LOG_PREFIX` | `tweetcli` | Prefix for rotating daily log filenames |

---

## Database Schema

### `tweets`

| Column | Type | Description |
|---|---|---|
| `tweet_id` | `TEXT PK` | Twitter tweet ID |
| `tweet_text` | `TEXT` | Full tweet text |
| `create_date` | `TIMESTAMPTZ` | UTC creation timestamp |
| `deleted_flag` | `BOOLEAN` | True if deleted via this tool |
| `lang` | `TEXT` | Language code |
| `fav_count` | `INT` | Favorite count at archive time |
| `retweet_count` | `INT` | Retweet count at archive time |

**Indexes:** `create_date`, `deleted_flag`, GIN trigram on `tweet_text`

### `audit_logs`

| Column | Type | Description |
|---|---|---|
| `id` | `UUID PK` | Auto-generated UUID |
| `tweet_id` | `TEXT` | Related tweet ID |
| `created_date` | `TIMESTAMPTZ` | When the event occurred |
| `action` | `TEXT` | Execution checkpoint/action (e.g. `delete`, `update_deleted_flag`) |
| `error_code` | `TEXT` | API error code (nullable) |
| `error_message` | `TEXT` | Full error description (nullable) |

---

## Makefile Targets

```bash
make build        # Build the binary
make tidy         # go mod tidy
make test         # Run all tests
make docker-up    # Start PostgreSQL + Valkey + Vault
make docker-down  # Stop and remove containers
make vault-seed   # Seed Vault dev server with placeholder creds
make setup        # Full local setup (docker-up + vault-seed + migrate + sample load)
make run-query    # Example query: --text golang
make clean        # Remove ./bin
```
