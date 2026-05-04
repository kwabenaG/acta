# AgentExec <=> ACTA

**Reliable HubSpot writes for AI agents. One endpoint. Idempotent. Retried. Audited.**

---

## 1. What this is

A backend service that AI agents call to perform write actions in HubSpot without duplicates, lost writes, or silent failures.

The caller is an LLM-powered application — not a human. The LLM emits a structured decision; AgentExec turns that decision into a reliable side effect in HubSpot.

```
LLM decides → POST /v1/execute → HubSpot updated → audit log
```

That is the whole product.

---

## 2. The problem we're solving

Teams shipping AI agents into production hit the same wall:

- LLMs **retry, branch, and re-invoke** their own loops. Without idempotency, the same decision fires the same HubSpot write 2–5 times.
- HubSpot returns 429s, 5xxs, and transient network errors. Hand-rolled retry logic is wrong more often than right.
- When something fails, there's no audit trail showing *which agent decision* caused *which API call* with *which result*.
- OAuth, token refresh, and secret storage get reimplemented in every codebase that touches a CRM.

The result: AI features that demo well, then get pulled from production after the first duplicate-deal incident.

---

## 3. What we are NOT building

- ❌ A general "AI action layer" across every SaaS tool (that's Composio, Arcade, Pica)
- ❌ A workflow builder or no-code UI (that's Zapier, n8n, Make)
- ❌ A chatbot or agent framework (that's LangChain, CrewAI)
- ❌ An MCP server catalog
- ❌ Anything that does reads — reads are easy and don't need this infrastructure

We are a narrow, opinionated **write reliability layer for one CRM**.

Breadth comes later, only after one action works for one customer in production.

---

## 4. Who this is for

Three caller profiles:

**1. SaaS companies adding AI features.** A sales-enablement product whose LLM decides to advance a deal stage. They don't want to own HubSpot OAuth, retry semantics, or idempotency.

**2. Internal AI agents at mid-size companies.** A Slack bot or RevOps automation whose LLM is calling HubSpot on behalf of the team. They want one audit log, not five.

**3. Vertical AI agent products (Sierra/Decagon shape).** Companies whose core product is the agent itself; CRM plumbing is a distraction.

In all three cases, the customer is **software, not a person.** No UI. Just an API.

---

## 5. MVP scope (v0)

**One action. One integration. One promise.**

| Aspect | Decision |
|---|---|
| Action | `update_deal_stage` only |
| Provider | HubSpot only |
| Auth | OAuth tokens stored in Postgres (private app token works for first customers) |
| Idempotency | `(user_id, idempotency_key)` unique — same key always returns same result |
| Retry | Up to 3 attempts, exponential backoff, only on 5xx / 429 / network errors |
| Recovery | Stale `running` tasks (>60s since last heartbeat) are reclaimable on next retry |
| Observability | Full attempt log per task in `task_steps` |
| Infra | Go monolith + Postgres. No queue. No microservices. No background workers. |

Anything outside this list is out of scope until a paying customer asks for it.

---

## 6. API contract

**`POST /v1/execute`**

```json
{
  "user_id": "uuid",
  "idempotency_key": "string",
  "action": "update_deal_stage",
  "data": {
    "deal_id": "12345",
    "stage": "closedwon"
  }
}
```

Response:

```json
{
  "task_id": "uuid",
  "status": "succeeded | running | failed",
  "result": { "status_code": 200, "body": {...} },
  "cached": false
}
```

The contract for the caller is simple:

> **The same `idempotency_key` is always safe to retry. A stuck task self-heals after 60s of silence.**

That sentence is the entire pitch.

---

## 7. Architecture

```
        ┌──────────────────────┐
        │   POST /v1/execute   │  Gin HTTP handler
        └──────────┬───────────┘
                   ▼
        ┌──────────────────────┐
        │     Executor         │  Idempotency + retry + heartbeat
        └────┬─────────────┬───┘
             ▼             ▼
     ┌────────────┐  ┌──────────────────┐
     │ PostgreSQL │  │ HubSpot Adapter  │
     │ (tasks +   │  │ (REST client)    │
     │  steps)    │  └────────┬─────────┘
     └────────────┘           ▼
                       HubSpot CRM API
```

That's the whole system. No queue. No worker tier. No scheduler.

---

## 8. Data model

**`users`** — `id`, `email`, `created_at`

**`integrations`** — `user_id`, `provider`, `access_token`, `refresh_token`, `expires_at`, unique on `(user_id, provider)`

**`tasks`** — `id`, `user_id`, `idempotency_key`, `action`, `status`, `input_json`, `result_json`, `error`, `updated_at`, unique on `(user_id, idempotency_key)`

**`task_steps`** — `task_id`, `attempt`, `status`, `request_json`, `response_json`, `error`, `finished_at`

`tasks.updated_at` is load-bearing: it's how we detect crashed-mid-execution rows without a reaper process.

---

## 9. Execution semantics

On every `POST /v1/execute`, the executor resolves the request into one of four cases:

| Existing row | Behavior |
|---|---|
| None | Insert new `running` task, execute |
| `succeeded` / `failed` | Return cached response |
| `running`, fresh (<60s) | Return current row, status `running` |
| `running`, stale (≥60s) | Conditional UPDATE takeover, re-execute |

Takeover is a single atomic SQL statement guarded by `WHERE status='running' AND updated_at < NOW() - interval`. If two callers ever race, exactly one wins. The other gets the row as-is.

During execution, the worker bumps `updated_at` before each attempt so a slow-but-alive task isn't mistaken for stale.

**Recovery is pull-based, not push-based.** No background process scans for stuck rows. The only trigger for recovery is the client retrying their own idempotency key, which is the natural retry pattern anyway.

---

## 10. Retry policy

- Max attempts: 3
- Backoff: 1s, 2s
- Retryable: 5xx, 429, network errors
- Non-retryable: 4xx (bad deal_id, bad stage, auth failure) — fail fast
- Every attempt persisted in `task_steps` with request, response, error, timestamps

---

## 11. What v1 looks like (NOT v0)

These are the **next** decisions, deliberately deferred:

- **OAuth flow** for HubSpot (currently: paste a private app token into `integrations.access_token`)
- **Token refresh** (schema is ready; logic is not)
- **One additional action** — picked by the first design partner, not by us. Likely `create_deal` or `update_contact`.
- **GET `/v1/tasks/:id`** for caller-side polling

Not in v1, ever:

- Other providers (Salesforce, Gmail, etc.)
- Workflow chaining
- Multi-step plans
- A UI of any kind
- Marketplace
- Multi-agent orchestration

If those become important, they belong in a separate product, not this one.

---

## 12. Risks (real ones)

**Composio / Arcade / Pica are already in this space.** Our wedge is *not* the integration count — it's reliability semantics that a vertical AI buyer can actually deploy to prod. We win by going deeper on one provider, not broader on many.

**Customers may want self-hosting.** Regulated buyers won't route CRM tokens through a US SaaS. The Go monolith design makes self-host viable from day one.

**MCP standardization may eat the API layer.** Mitigation: expose an MCP-compatible surface alongside REST in v1, so we're a runtime, not a competing protocol.

**Buying signal is unproven.** The whole thesis collapses if no AI agent team is currently scared of duplicate CRM writes. The next step is finding one such team — not writing more code.

---

## 13. The one-sentence pitch

> AgentExec is the execution layer that lets AI agents update HubSpot without duplicating, dropping, or silently failing on writes.

Everything in this document exists to make that sentence true for one action, then defensible for two, then ten.

---

## 14. Status

- ✅ MVP code scaffolded: Go + Postgres, `POST /v1/execute`, idempotency, retry, crash recovery, audit log
- ⏳ First design partner: not yet identified — **this is the blocker, not the code**
- ⏳ HubSpot OAuth flow: deferred until customer #1
- ⏳ Second action: deferred until customer #1 tells us what it is
