# Tweet Archive Manager (`tweetcli`)

A **clean-architecture Go CLI** for managing a Twitter/X tweet archive: load from the standard Twitter data export, query with rich filters, and delete tweets via the Twitter API using an event-driven workflow.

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
./bin/tweetcli load --file ./twitter-2024-01-01-archive.zip

# Extracted tweet.js
./bin/tweetcli load --file ./data/tweet.js

# Plain JSON (e.g., testdata)
./bin/tweetcli load --file ./testdata/tweets.json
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
  -f, --file string   Path to archive file (ZIP, tweet.js, or tweets.json)
```

```bash
tweetcli load --file ./twitter-archive.zip
```

---

### `tweetcli query`

Provide **exactly one** of `--date`, `--text`, or `--year-from`/`--year-to`.

```
Flags:
      --date string     Filter by exact date (YYYY-MM-DD)
      --text string     Filter by text substring (case-insensitive)
      --year-from int   Start year for range filter
      --year-to int     End year for range filter (defaults to --year-from)
      --json            Output results as JSON
```

```bash
tweetcli query --date 2023-01-08
tweetcli query --text "golang" --json
tweetcli query --year-from 2020 --year-to 2022
```

---

### `tweetcli delete`

Triggers the full event-driven deletion workflow.

```
Flags:
      --id stringArray   Tweet ID to delete (repeatable)
```

```bash
tweetcli delete --id 1612345678901234001
tweetcli delete --id 111 --id 222 --id 333
```

**Deletion Workflow:**

```
CLI → publish tweet:delete
        ↓
  [delete subscriber]
    ↓ Twitter API DELETE /2/tweets/{id}
    ↓ success → publish tweet:update
    ↓ failure → insert audit_log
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
| `action` | `TEXT` | `DELETE_TWEET` or `UPDATE_DELETED_FLAG` |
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
