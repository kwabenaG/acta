# CLAUDE.md — Project rules for ACTA / AgentExec

Read [`AgentExec.md`](./AgentExec.md) for product spec, scope, and positioning before doing any work. The boundaries in §3 ("What we are NOT building") and §11 ("Not in v1, ever") are load-bearing — do not propose features that violate them.

## Stack
- Go (Gin) + PostgreSQL — single binary, no queue, no microservices
- Python demo agent uses Anthropic SDK + `requests` against the local server
- TimescaleDB / Redis are NOT part of this project

## Working principles
1. **One action only**: `update_deal_stage`. Do not add other HubSpot actions, other providers, OAuth flows, UIs, workflows, or queues until a paying customer asks.
2. **Idempotency is the product.** Any change that touches `tasks`, `task_steps`, or the executor must preserve: same `idempotency_key` → same response, no duplicate HubSpot writes, full attempt log.
3. **Pull-based recovery only.** Stale `running` tasks are reclaimed when a client retries their own idempotency key. Do not add reapers, schedulers, or background goroutines.
4. **Fail fast on 4xx, retry on 5xx/429/network.** Do not blanket-retry — the `APIError.Retryable` distinction matters.
5. **Audit log is non-negotiable.** Every attempt writes a `task_steps` row with request, response, error, and timestamps.

## Code style
- No comments unless the WHY is non-obvious (constraints, invariants, workarounds). Don't narrate WHAT the code does.
- Don't add error handling for impossible cases. Validate at boundaries (HTTP handler, HubSpot adapter), trust internal calls.
- Don't add abstractions for hypothetical future providers. Three similar lines beats a premature interface.
- Prefer editing existing files over creating new ones.

## Git / PR conventions
- **Never commit to `main` directly.** Use feature branches (`feat/`, `fix/`, `refactor/`, `chore/`) and open a PR.
- **Do NOT add `Co-Authored-By: Claude` or any "Generated with Claude Code" footer to commits or PRs.**
- Commit messages: imperative subject under 70 chars; body explains the why if non-obvious.
- Pre-commit (when configured): run `go build ./...` and `go vet ./...` before committing.

## What's done (don't redo)
- MVP server: `POST /v1/execute`, idempotency, retry, heartbeat, stale-task recovery
- Demo agent: `demo/agent.py` calls the local server; `demo/seed.py` seeds a user + HubSpot integration row
- End-to-end verified against a real HubSpot sandbox on 2026-05-04

## What's blocking — and what isn't
- **Blocking:** finding the first design partner. Code is sufficient.
- **Not blocking:** OAuth, second action, second provider, dashboard, hosting, landing page.

If a request would expand scope before there's a customer, push back and point at AgentExec.md §3 / §11.
