# Contract Intelligence Pipeline — AI Build Spec

## Purpose

Build a focused backend service in Go that demonstrates the core contract-to-payment loop:
1. Accept raw healthcare contract text, call an LLM (via OpenRouter) to extract structured reimbursement rules, and persist them
2. Accept a batch of medical claims, validate each against the stored rules, and return expected vs actual payment with variance

Two endpoints. Clean domain modeling. That's it.

This is a weekend portfolio project demonstrating: LLM integration with structured output, a rule engine, idempotent claim submission, and correct Go error handling — all in Go + PostgreSQL.

---

## Tech Stack

- **Language:** Go 1.22+
- **Database:** PostgreSQL 15+ (via `pgx/v5`)
- **LLM:** OpenRouter API (OpenAI-compatible, model: `any-reliable-free-model`)
- **HTTP Framework:** `chi` router
- **Config:** environment variables via `godotenv`
- **Migrations:** plain `.sql` files in `migrations/` run on startup
- **Containerization:** `docker-compose.yml` with `app` + `postgres` services

---

## Project Structure

```
contract-intelligence/
├── cmd/
│   └── server/
│       └── main.go              # entrypoint, wires everything
├── internal/
│   ├── config/
│   │   └── config.go            # loads env vars into a Config struct
│   ├── db/
│   │   └── db.go                # pgx pool setup, migration runner
│   ├── llm/
│   │   └── client.go            # OpenRouter HTTP client
│   ├── contracts/
│   │   ├── handler.go           # HTTP handlers
│   │   ├── service.go           # business logic
│   │   └── repository.go        # DB queries
│   └── claims/
│       ├── handler.go
│       ├── service.go
│       └── repository.go
├── migrations/
│   ├── 001_create_contracts.sql
│   ├── 002_create_contract_rules.sql
│   └── 003_create_claims.sql
├── .env.example
├── docker-compose.yml
├── go.mod
└── README.md
```

---

## Database Schema

### Migration 001 — contracts table

```sql
CREATE TABLE contracts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    raw_text    TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Migration 002 — contract_rules table

```sql
CREATE TABLE contract_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    contract_id     UUID NOT NULL REFERENCES contracts(id) ON DELETE CASCADE,
    procedure_code  TEXT NOT NULL,
    network_type    TEXT NOT NULL DEFAULT 'in_network',  -- 'in_network' | 'out_of_network'
    rate            NUMERIC(10, 2) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (contract_id, procedure_code, network_type)
);
```

### Migration 003 — claims table

```sql
CREATE TABLE claims (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    external_id     TEXT NOT NULL UNIQUE,   -- idempotency key supplied by caller
    contract_id     UUID NOT NULL REFERENCES contracts(id),
    procedure_code  TEXT NOT NULL,
    network_type    TEXT NOT NULL DEFAULT 'in_network',
    paid_amount     NUMERIC(10, 2) NOT NULL,
    expected_amount NUMERIC(10, 2),         -- null if no matching rule found
    variance        NUMERIC(10, 2),         -- expected - paid (negative = underpayment)
    status          TEXT NOT NULL DEFAULT 'pending',  -- 'validated' | 'no_rule'
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

---

## Environment Variables

```env
DATABASE_URL=postgres://postgres:postgres@localhost:5432/contract_intelligence?sslmode=disable
OPENROUTER_API_KEY=sk-or-...
OPENROUTER_MODEL=anthropic/claude-3.5-haiku
PORT=8080
```

---

## API Endpoints

### 1. Parse Contract — `POST /contracts/parse`

**Purpose:** Accept raw contract text, call LLM to extract structured rules, persist contract + rules.

**Request body:**
```json
{
  "name": "BlueCross 2024 Provider Agreement",
  "text": "Procedure 99213 reimbursed at $150 in-network. Out-of-network reimbursed at 50% of contracted rate. Procedure 99214 reimbursed at $200 in-network."
}
```

**LLM prompt (system):**
```
You are a healthcare contract parser. Extract all procedure reimbursement rules from the contract text provided.
Return ONLY a valid JSON array. No explanation. No markdown. No code fences.

Each object must have:
- "procedure_code": string (e.g. "99213")
- "network_type": "in_network" or "out_of_network"
- "rate": number (dollar amount)

If out-of-network is expressed as a percentage of in-network, calculate the actual dollar amount.
If a rule is ambiguous, omit it.
```

**LLM prompt (user):** the raw contract text

After receiving the LLM response, attempt to `json.Unmarshal` into `[]ContractRule`. If parsing fails, return HTTP 422 with `{"error": "LLM returned unparseable output", "code": "LLM_PARSE_ERROR"}`. If successful, persist and return HTTP 201.

**Response (201):**
```json
{
  "contract_id": "uuid",
  "name": "BlueCross 2024 Provider Agreement",
  "rules_extracted": 3,
  "rules": [
    { "procedure_code": "99213", "network_type": "in_network", "rate": 150.00 },
    { "procedure_code": "99213", "network_type": "out_of_network", "rate": 75.00 },
    { "procedure_code": "99214", "network_type": "in_network", "rate": 200.00 }
  ]
}
```

---

### 2. Validate Claims — `POST /claims/validate`

**Purpose:** Accept a batch of claims, validate each against the stored rules for the given contract, return variance for every claim. Idempotent on `external_id`.

**Request body:**
```json
{
  "contract_id": "uuid",
  "claims": [
    { "external_id": "CLM-001", "procedure_code": "99213", "network_type": "in_network", "paid_amount": 110.00 },
    { "external_id": "CLM-002", "procedure_code": "99213", "network_type": "in_network", "paid_amount": 150.00 },
    { "external_id": "CLM-003", "procedure_code": "99999", "network_type": "in_network", "paid_amount": 80.00 }
  ]
}
```

**Processing logic:**
- Load all contract rules for the given `contract_id` once, build an in-memory map: `map[procedureCode+networkType]rate`
- For each claim:
  - Look up the rule. If no match: status = `no_rule`, expected = null, variance = null
  - If match: expected = rule.rate, variance = rule.rate - paid_amount, status = `validated`
- Batch insert with `INSERT ... ON CONFLICT (external_id) DO NOTHING` — already-existing claims are silently skipped, not errors

**Response (200):**
```json
{
  "total": 3,
  "validated": 2,
  "no_rule": 1,
  "results": [
    { "external_id": "CLM-001", "status": "validated", "expected": 150.00, "actual": 110.00, "variance": -40.00 },
    { "external_id": "CLM-002", "status": "validated", "expected": 150.00, "actual": 150.00, "variance": 0.00 },
    { "external_id": "CLM-003", "status": "no_rule",   "expected": null,   "actual": 80.00,  "variance": null }
  ]
}
```

---

### 3. Health Check — `GET /health`

```json
{ "status": "ok", "db": "ok" }
```

Checks DB connectivity with a `SELECT 1`.

---

## OpenRouter LLM Client

Implement a thin HTTP client in `internal/llm/client.go`:

```go
type Client struct {
    apiKey     string
    model      string
    httpClient *http.Client
}

type Message struct {
    Role    string `json:"role"`
    Content string `json:"content"`
}

type CompletionRequest struct {
    Model    string    `json:"model"`
    Messages []Message `json:"messages"`
}

type CompletionResponse struct {
    Choices []struct {
        Message struct {
            Content string `json:"content"`
        } `json:"message"`
    } `json:"choices"`
}

func (c *Client) Complete(ctx context.Context, systemPrompt, userPrompt string) (string, error)
```

- Base URL: `https://openrouter.ai/api/v1/chat/completions`
- Auth header: `Authorization: Bearer {api_key}`
- Also set header: `HTTP-Referer: https://github.com/sumanth/contract-intelligence`
- Timeout: 30 seconds
- On non-2xx response: return descriptive error including the status code

---

## Docker Compose

```yaml
version: '3.9'
services:
  postgres:
    image: postgres:15-alpine
    environment:
      POSTGRES_DB: contract_intelligence
      POSTGRES_USER: postgres
      POSTGRES_PASSWORD: postgres
    ports:
      - "5432:5432"
    volumes:
      - pgdata:/var/lib/postgresql/data

  app:
    build: .
    ports:
      - "8080:8080"
    environment:
      DATABASE_URL: postgres://postgres:postgres@postgres:5432/contract_intelligence?sslmode=disable
      OPENROUTER_API_KEY: ${OPENROUTER_API_KEY}
      OPENROUTER_MODEL: anthropic/claude-3.5-haiku
      PORT: 8080
    depends_on:
      - postgres

volumes:
  pgdata:
```

---

## Dockerfile

```dockerfile
FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o server ./cmd/server

FROM alpine:3.19
WORKDIR /app
COPY --from=builder /app/server .
EXPOSE 8080
CMD ["./server"]
```

---

## Error Handling Rules

- All handlers return consistent JSON errors: `{"error": "message", "code": "SNAKE_CASE_CODE"}`
- HTTP 400 — invalid request body or missing required fields
- HTTP 404 — contract not found
- HTTP 422 — LLM returned unparseable output
- HTTP 500 — DB or LLM call failure
- Never expose internal error details (stack traces, SQL) in 5xx responses — log them server-side only

---

## README Must Include

1. **What this is** — one short paragraph written for a technical reader, explaining the business problem: contracts are static PDFs, claims engines don't know the rules, underpayments go undetected
2. **Architecture diagram** — ASCII flow:
   ```
   Raw Contract Text
         ↓
   LLM (OpenRouter) → structured rules
         ↓
   contract_rules (Postgres)

   Claims Batch
         ↓
   Rules Engine (in-memory rule map)
         ↓
   expected vs actual → variance
         ↓
