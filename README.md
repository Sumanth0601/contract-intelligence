# Contract Intelligence

Healthcare payers send providers a contract listing reimbursement rates per procedure code. When claims arrive, most claims engines don't check the contract — they just process the payment. Underpayments accumulate silently. This service fixes that: it parses a raw contract with an LLM, stores the extracted rules in Postgres, and then validates a batch of claims against those rules — returning the expected vs. actual payment and variance for every line.

## Architecture

```
Raw Contract Text
      ↓
LLM (OpenRouter / claude-3.5-haiku) → structured rules
      ↓
contract_rules (Postgres)

Claims Batch
      ↓
Rules Engine (in-memory rule map)
      ↓
expected vs actual → variance
      ↓
claims (Postgres)
```

## Stack

- **Go 1.22** · chi router
- **PostgreSQL 15** · pgx/v5
- **OpenRouter** (OpenAI-compatible) · `anthropic/claude-3.5-haiku`

## Quick start

### Prerequisites

- Docker & Docker Compose
- An [OpenRouter](https://openrouter.ai) API key

### Run with Docker Compose

```bash
cp .env.example .env
# set OPENROUTER_API_KEY in .env
docker compose up --build
```

### Run locally (postgres only in Docker)

```bash
cp .env.example .env
# edit DATABASE_URL and OPENROUTER_API_KEY

docker compose up postgres -d
go run ./cmd/server
```

Migrations run automatically on startup.

---

## API

### Health check

```bash
curl http://localhost:8080/health
# {"status":"ok","db":"ok"}
```

### Parse a contract — `POST /contracts/parse`

```bash
curl -X POST http://localhost:8080/contracts/parse \
  -H "Content-Type: application/json" \
  -d '{
    "name": "BlueCross 2024 Provider Agreement",
    "text": "Procedure 99213 reimbursed at $150 in-network. Out-of-network reimbursed at 50% of contracted rate. Procedure 99214 reimbursed at $200 in-network."
  }'
```

Response `201`:

```json
{
  "contract_id": "3f4a...",
  "name": "BlueCross 2024 Provider Agreement",
  "rules_extracted": 3,
  "rules": [
    { "procedure_code": "99213", "network_type": "in_network",     "rate": 150.00 },
    { "procedure_code": "99213", "network_type": "out_of_network", "rate": 75.00  },
    { "procedure_code": "99214", "network_type": "in_network",     "rate": 200.00 }
  ]
}
```

### Validate claims — `POST /claims/validate`

```bash
curl -X POST http://localhost:8080/claims/validate \
  -H "Content-Type: application/json" \
  -d '{
    "contract_id": "<contract_id>",
    "claims": [
      { "external_id": "CLM-001", "procedure_code": "99213", "network_type": "in_network", "paid_amount": 110.00 },
      { "external_id": "CLM-002", "procedure_code": "99213", "network_type": "in_network", "paid_amount": 150.00 },
      { "external_id": "CLM-003", "procedure_code": "99999", "network_type": "in_network", "paid_amount": 80.00  }
    ]
  }'
```

Response `200`:

```json
{
  "total": 3,
  "validated": 2,
  "no_rule": 1,
  "results": [
    { "external_id": "CLM-001", "status": "validated", "expected": 150.00, "actual": 110.00, "variance": -40.00 },
    { "external_id": "CLM-002", "status": "validated", "expected": 150.00, "actual": 150.00, "variance": 0.00   },
    { "external_id": "CLM-003", "status": "no_rule",   "expected": null,   "actual": 80.00,  "variance": null   }
  ]
}
```

Claim submission is **idempotent** on `external_id` — re-submitting the same `external_id` is silently ignored.

---

## Error responses

All errors follow the same shape:

```json
{ "error": "human readable message", "code": "SNAKE_CASE_CODE" }
```

| Status | Code | Meaning |
|--------|------|---------|
| 400 | `INVALID_REQUEST` / `MISSING_FIELDS` | Bad request body |
| 404 | `CONTRACT_NOT_FOUND` | Unknown contract_id |
| 422 | `LLM_PARSE_ERROR` | LLM returned non-JSON output |
| 500 | `INTERNAL_ERROR` | DB or LLM failure (details logged server-side) |

---

## Proof of Concept

Start the service and test the full flow:

```bash
docker compose up postgres -d
go run ./cmd/server
```

### Step 1: Parse a contract

```bash
curl -X POST http://localhost:8080/contracts/parse \
  -H "Content-Type: application/json" \
  -d '{"name":"BlueCross 2024","text":"Procedure 99213 reimbursed at $150 in-network. Procedure 99214 reimbursed at $200 in-network. Out-of-network reimbursed at 50% of contracted rate."}'
```

**Response:**
```json
{
  "contract_id": "fb8c9bb9-83c8-421d-a077-bd5c69bfdaa7",
  "name": "BlueCross 2024",
  "rules_extracted": 4,
  "rules": [
    {
      "procedure_code": "99213",
      "network_type": "in_network",
      "rate": 150
    },
    {
      "procedure_code": "99213",
      "network_type": "out_of_network",
      "rate": 75
    },
    {
      "procedure_code": "99214",
      "network_type": "in_network",
      "rate": 200
    },
    {
      "procedure_code": "99214",
      "network_type": "out_of_network",
      "rate": 100
    }
  ]
}
```

**What happened:** The LLM parsed the raw contract text, extracted procedure codes and rates, calculated out-of-network rates (50% of in-network), and stored everything in Postgres.

### Step 2: Validate claims against the contract

```bash
curl -X POST http://localhost:8080/claims/validate \
  -H "Content-Type: application/json" \
  -d '{"contract_id":"fb8c9bb9-83c8-421d-a077-bd5c69bfdaa7","claims":[{"external_id":"CLM-001","procedure_code":"99213","network_type":"in_network","paid_amount":110},{"external_id":"CLM-002","procedure_code":"99213","network_type":"in_network","paid_amount":150},{"external_id":"CLM-003","procedure_code":"99999","network_type":"in_network","paid_amount":80}]}'
```

**Response:**
```json
{
  "total": 3,
  "validated": 2,
  "no_rule": 1,
  "results": [
    {
      "external_id": "CLM-001",
      "status": "validated",
      "expected": 150,
      "actual": 110,
      "variance": 40
    },
    {
      "external_id": "CLM-002",
      "status": "validated",
      "expected": 150,
      "actual": 150,
      "variance": 0
    },
    {
      "external_id": "CLM-003",
      "status": "no_rule",
      "expected": null,
      "actual": 80,
      "variance": null
    }
  ]
}
```

**Results:**
- **CLM-001**: ⚠️ Underpaid by $40 — paid $110 but should have received $150
- **CLM-002**: ✓ Correct — paid exactly $150
- **CLM-003**: ❓ No matching rule — procedure code 99999 not in contract, can't validate
