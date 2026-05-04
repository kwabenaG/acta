# ACTA — AgentExec

**Reliable HubSpot writes for AI agents. One endpoint. Idempotent. Retried. Audited.**

A backend service that AI agents call to perform write actions in HubSpot without duplicates, lost writes, or silent failures. The caller is an LLM-powered application — not a human. The LLM emits a structured decision; ACTA turns that decision into a reliable side effect in HubSpot.

```
LLM decides → POST /v1/execute → HubSpot updated → audit log
```

See [AgentExec.md](./AgentExec.md) for the full spec, positioning, and roadmap.

---

## Quick start

```bash
# 1. Database
createdb agentexec
psql "postgres://localhost:5432/agentexec?sslmode=disable" -f migrations/001_init.sql

# 2. Server
export DATABASE_URL="postgres://localhost:5432/agentexec?sslmode=disable"
go run ./cmd/server   # listens on :8080

# 3. Seed a user with a HubSpot private-app token
cd demo
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
cp .env.example .env   # fill in ANTHROPIC_API_KEY + HUBSPOT_PRIVATE_APP_TOKEN
USER_ID=$(python seed.py)

# 4. Run the demo agent
python agent.py "$USER_ID" "Move deal 12345 to closed-won"
```

## API

```http
POST /v1/execute
{
  "user_id": "uuid",
  "idempotency_key": "string",
  "action": "update_deal_stage",
  "data": { "deal_id": "12345", "stage": "closedwon" }
}
```

The contract: **the same `idempotency_key` is always safe to retry. A stuck task self-heals after 60s of silence.**

## Status

MVP — verified end-to-end against a real HubSpot sandbox. Looking for the first design partner.
