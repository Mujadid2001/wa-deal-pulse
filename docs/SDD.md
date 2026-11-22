# Software Design Document (SDD)

**Product:** WhatsApp Deal-Recovery & CRM Auto-Logger (working title) **Version:** 1.0 – Draft for Review **Date:** 22 November 2026 **Status:** MVP stack locked **Companion document:** SRS v1.0

## 1. Purpose and Design Goals

This document turns the SRS into a buildable design for a solo developer shipping the MVP in 14 days. It fixes the stack, the data model, and the core flows.

| Goal | Design consequence |
| --- | --- |
| First reply in 5 seconds (p95) | Acknowledge the webhook fast, process in a worker, keep the LLM call to one round trip |
| Never talk over a human | Takeover lock is checked on every send, and Postgres is the source of truth |
| Safe for many clients | Every table carries `client_id`; secrets are encrypted per client |
| Cheap and simple to run | One Go binary, one repo, Postgres-native queue, Redis only for locks and rate limits |
| No lost messages | Idempotent inserts and transactional job enqueue |

## 2. Technology Stack Decisions

| Layer | Choice | Why | Trade-off to watch |
| --- | --- | --- | --- |
| Language | Go (current stable release) | Fast, low memory, one static binary, strong concurrency for webhooks | Fewer AI helper libraries than Python |
| HTTP framework | Gin | Built on `net/http`, so River, middleware, and HTMX templates work without adapters | Fiber is slightly faster, but traffic here is tiny and fasthttp breaks `net/http` compatibility |
| Database | PostgreSQL on Neon (Supabase as fallback) | System of record; free tier fits the MVP | Neon free instances can auto-suspend: disable that or keep warm, or cold starts break the 5s target |
| DB access | pgx v5, sqlc, goose migrations | Type-safe queries without an ORM | Requires writing SQL by hand |
| Jobs and timers | River (Postgres-native queue) | Transactional enqueue, scheduled jobs, retries, periodic jobs; no Redis polling cost | Job throughput bound by Postgres, which is ample at this scale |
| Redis | Upstash via go-redis | Takeover lock fast path, rate limits | Billed per command: keep it to a few ops per message, never poll |
| LLM | Anthropic Claude through the official Go SDK, behind a `Provider` interface | Strong instruction following and structured output; client supplies the key (BYOK) | Pin and verify model names and pricing at build time |
| WhatsApp | Meta Cloud API, direct, client-owned credentials | No middleman fees | Each client needs their own Meta app and a per-client webhook URL |
| Human detection | Coexistence message echoes plus a `/pause` command fallback | Works for reps using the WhatsApp Business app; fallback never fails silently | Echo availability depends on the client's number setup |
| Google Sheets | Sheets API v4, service account | Client only clicks Share; no OAuth review | Quotas: batch writes and back off on errors |
| Admin UI | Go `html/template` + HTMX in the same binary | No separate frontend build or deploy | Basic look; fine for an operator-only panel |
| Hosting | Railway or Render, always-on paid instance | Git-push deploys, built-in HTTPS | Never use a sleeping free tier for real clients |
| Local demos | Cloudflare Tunnel (`cloudflared`) | Free HTTPS webhook URL from a laptop | Laptop must stay online during demos |
| Payments | Paddle (Merchant of Record) | Handles global tax and billing | Manual subscription link for the first clients is acceptable |
| Observability | `slog` JSON logs, Sentry or similar, uptime check on `/healthz` | Enough to debug a pilot | Add metrics later |
| CI/CD | GitHub Actions: test, lint, build; auto-deploy on merge to main | Small and repeatable | None for MVP |

## 3. System Architecture

&#91;embedded content: architecture diagram · 1 service, 2 data stores, 3 external services\]

The webhook handler acknowledges Meta quickly and enqueues a job; River workers call Claude, send replies, and sync Sheets, while Postgres holds state and Redis holds locks and rate limits.

## 4. Component Responsibilities

The MVP ships as one Go binary that runs both the web server and the River workers. Split them into two processes only when load requires it.

| Component | Responsibility |
| --- | --- |
| Webhook handler | Verify signature, persist the message idempotently, enqueue a job, return 200 |
| Conversation worker | Run guards, call Claude, validate extraction, send the reply, update the lead |
| Takeover classifier | Decide whether an echoed outbound message was sent by a human, then set the lock |
| Follow-up worker | Re-check conditions at run time, then send the contextual nudge or template |
| Sync worker | Upsert the lead row in Google Sheets or POST to the CRM webhook, with retries |
| Brief worker | Build and send the nightly owner summary |
| LLM provider layer | One interface, one Claude implementation, timeouts and fallback text |
| WhatsApp client | Send text and template messages, parse webhooks |
| Admin UI | Client setup, knowledge base, conversation log, pause and resume, kill switch |

## 5. Core Flows

### 5.1 Inbound message to reply

1. Meta calls `POST /webhooks/whatsapp/{client_token}`.
2. The handler verifies `X-Hub-Signature-256` with that client's app secret and rejects invalid requests.
3. In one database transaction it inserts the message (unique on `wa_message_id`, so duplicates are ignored), updates the conversation, and enqueues a `handle_inbound` job. It then returns 200.
4. The worker takes a per-conversation advisory lock so messages are handled in order.
5. It checks the kill switch, opt-out, takeover lock (Redis first, Postgres as fallback), and rate limits. If any blocks, it stops; the message stays logged.
6. It loads the knowledge base, the last messages, and the lead's known fields.
7. It calls Claude once. The response contains the reply text, the extracted fields, and the next action (ask, offer slot, or escalate).
8. It validates the extraction against the JSON schema. One retry on failure; otherwise the lead is marked `needs_review`.
9. It sends the reply through the Cloud API and stores the outbound message with its `wa_message_id` and `sender_type = ai`.
10. It upserts the lead, enqueues `sync_lead`, and schedules follow-ups if the lead is qualified.

If a newer inbound message arrived while the job ran, the draft is discarded and one reply goes to the latest message.

### 5.2 Human takeover

- **Detection:** the Cloud API echoes messages a rep sends from the WhatsApp Business app. The classifier compares the echoed `wa_message_id` with messages the system sent.
- **Race handling:** an echo can arrive before the AI's own send is stored. An unknown echo is re-checked by a delayed job a few seconds later before it counts as human.
- **Effect:** set `conversations.takeover_until` in Postgres and `lock:convo:{id}` in Redis with a 12 to 24 hour TTL, mark the lead `human_active`, and write an audit event.
- **Fallback:** a rep or the owner sends `/pause` or `/resume` to the business number, or uses the admin panel. This covers numbers where echoes are unavailable.
- **Rule:** the send step always re-checks the lock immediately before calling the Cloud API.

### 5.3 Follow-ups

- When the AI sends the last message to a qualified lead, two River jobs are scheduled: follow-up 1 and follow-up 2.
- Jobs are never relied on to be cancelled. At run time each job re-reads the lead and skips if the lead replied, a human took over, the lead opted out, or a booking exists. Cancelling in River is done as a best effort on top.
- Inside the 24-hour customer service window the job sends free-form text. Outside it, the job sends an approved template.
- Sending respects the client's business hours and time zone. Maximum two automated follow-ups per lead.

### 5.4 Nightly owner brief

A River periodic job runs every minute, finds clients whose local brief time has arrived, and enqueues one `send_brief` job each. The brief counts new, hot, silent, and booked leads from Postgres. Because the owner may not have messaged the business number in the last 24 hours, the brief is sent as an approved utility template with variables.

### 5.5 CRM and Sheets sync

The lead row stores its `sheet_row` after the first write, so later updates target that row directly. Writes are batched and retried with exponential backoff. Failures after the retry limit land in `sync_logs` as dead letters and show in the admin panel.

### 5.6 Latency budget (design targets, to be measured in the pilot)

| Step | Target |
| --- | --- |
| Verify, persist, enqueue, return 200 | ≤ 200 ms |
| Queue pickup | ≤ 300 ms |
| Claude call (hard timeout 4 s, then fallback text) | ≤ 3 s typical |
| Cloud API send | ≤ 500 ms |
| Total to reply sent | ≤ 4 s typical, 5 s p95 |

## 6. Data Model

### 6.1 PostgreSQL

| Table | Key columns | Notes |
| --- | --- | --- |
| `clients` | id, name, plan, timezone, business\_hours, brief\_time, status | Tenant root |
| `whatsapp_numbers` | id, client\_id, phone\_number\_id, display\_phone, webhook\_token, verify\_token, owner\_phone, kill\_switch, coexistence | One row per connected number |
| `client_secrets` | client\_id, kind, ciphertext, key\_version | WhatsApp token, app secret, LLM key; encrypted |
| `knowledge_bases` | id, client\_id, faq, pricing, services, tone, qualifying\_questions, version | Versioned so replies are reproducible |
| `leads` | id, client\_id, number\_id, phone, name, service\_needed, budget, urgency, status, score, sheet\_row, last\_inbound\_at | Unique on (client\_id, phone) |
| `conversations` | id, lead\_id, takeover\_until, opted\_out, last\_inbound\_at, last\_outbound\_at, window\_expires\_at | One active conversation per lead |
| `messages` | id, conversation\_id, direction, sender\_type, body, wa\_message\_id, delivery\_status, created\_at | Unique on `wa_message_id`; sender\_type is lead, ai, or human |
| `follow_ups` | id, lead\_id, kind, scheduled\_at, status, sent\_at | Audit of intent; River holds the job |
| `sync_logs` | id, lead\_id, target, status, attempts, error, created\_at | Dead letters visible in admin |
| `audit_events` | id, client\_id, type, payload, created\_at | Lock set, expire, release, kill switch |
| `river_*` | managed by River | Do not edit by hand |

Indexes: `messages(conversation_id, created_at)`, `leads(client_id, status, last_inbound_at)`, `follow_ups(status, scheduled_at)`.

### 6.2 Redis (fast path only)

| Key | Purpose | TTL |
| --- | --- | --- |
| `lock:convo:{conversation_id}` | Takeover lock | 12 to 24 h |
| `rl:num:{number_id}:{minute}` | Per-number send rate | 2 min |
| `rl:lead:{lead_id}:{hour}` | Per-lead reply rate | 2 h |
| `kill:num:{number_id}` | Cached kill switch | none; refreshed from Postgres |

If Redis is unavailable, the worker reads `takeover_until` and `kill_switch` from Postgres and keeps working.

## 7. Lead Status Transitions

| From | Event | To |
| --- | --- | --- |
| (none) | First inbound message | `new` |
| `new` | First reply sent | `qualifying` |
| `qualifying` | Service, budget, timeline captured | `qualified` |
| `qualified` | Lead accepts a slot | `booked` |
| any active | Human echo or `/pause` | `human_active` |
| `human_active` | Lock expires or `/resume` | previous state |
| `qualified` | Follow-up sent | `follow_up_sent` |
| `follow_up_sent` | Final nudge with no reply | `cold` |
| any | Lead sends STOP | `opted_out` |
| any | Extraction fails twice | `needs_review` |

## 8. Interfaces

| Endpoint | Purpose |
| --- | --- |
| `GET /webhooks/whatsapp/{client_token}` | Meta verification challenge using the client's verify token |
| `POST /webhooks/whatsapp/{client_token}` | Inbound messages, echoes, and delivery statuses |
| `GET /healthz` | Liveness and database check for the uptime monitor |
| `/admin/login` | Operator login with a hashed password and session cookie |
| `/admin/clients`, `/admin/clients/{id}` | Create and edit client, numbers, and credentials |
| `/admin/clients/{id}/knowledge` | Edit FAQ, pricing, tone, qualifying questions |
| `/admin/conversations`, `/admin/conversations/{id}` | Log, pause, resume |
| `/admin/numbers/{id}/kill-switch` | Pause all AI replies on a number |

Because each client owns their Meta app, every client points their webhook at their own unique URL and signs requests with their own app secret. Becoming a Meta Tech Provider with Embedded Signup would remove this manual step; treat it as a post-MVP upgrade.

## 9. LLM Design

- **Models:** `claude-haiku-5-5` for replies and extraction (fast, low cost). A config flag can escalate hard conversations to `claude-sonnet-5-5`. Verify current model names and pricing before launch.
- **Single call per turn:** a tool-use style response returns reply text, extracted fields, and next action together, so one round trip covers both.
- **Prompt layout:** fixed system rules, then the client's knowledge base, then lead fields already captured, then the recent messages.
- **Guardrails:** answer only from the knowledge base; never state prices or availability that are not in it; hand off to a human when confidence is low or the lead asks for something outside scope; no medical or legal claims.
- **Validation:** every extraction is checked against the strict JSON schema before it is saved.
- **Failure path:** on timeout or error, send a safe fallback message, flag the lead for review, and raise an alert.
- **BYOK:** the client's key is decrypted only inside the worker for the duration of the call and never logged.

## 10. Security and Multi-Tenancy

- Verify the Meta signature on every webhook before reading the body.
- Encrypt all client secrets with AES-256-GCM using a master key from the host's secret store; keep a `key_version` to allow rotation.
- Every query filters by `client_id`; admin routes check it again before returning data.
- Redact phone numbers and message bodies from application logs; keep them only in the database.
- Store only what the SRS needs; support deletion on request within 30 days.
- Opt-out is honored at the database level so no job can message an opted-out lead.

## 11. Deployment and Operations

| Environment | Where | Notes |
| --- | --- | --- |
| Local demo | Laptop with Cloudflare Tunnel, Neon and Upstash free tiers | For the 45-second demo and early tests only |
| Pilot and production | Railway or Render always-on instance, Neon Postgres, Upstash Redis | One service running web and workers; deploy on merge to main |

Operations checklist: run goose migrations on deploy, expose `/healthz`, set an uptime monitor, alert on job failures and dead letters, and back up Postgres on the provider's schedule.

Configuration is by environment variables: database URL, Redis URL, master encryption key, admin session secret, and Sentry DSN. Client credentials live in the encrypted `client_secrets` table, not in the environment.

## 12. Code Structure

```text
/cmd/app            main: starts HTTP server and River workers
/internal/webhook   signature check, parsing, idempotent persist
/internal/convo     conversation worker, guards, state machine
/internal/takeover  echo classifier, lock, /pause and /resume
/internal/followup  scheduling and run-time validation
/internal/llm       Provider interface, Claude implementation, prompts, schema
/internal/wa        Cloud API client and templates
/internal/sync      Google Sheets and CRM webhook writers
/internal/brief     nightly summary builder
/internal/admin     handlers, templates, HTMX partials
/internal/store     sqlc queries, migrations
/internal/crypto    envelope encryption helpers
```

## 13. Testing Strategy

| Level | What it covers |
| --- | --- |
| Unit | Signature check, state transitions, extraction schema validation, lock logic |
| Integration | Postgres and Redis in containers: duplicate webhooks, transactional enqueue, lock expiry |
| Fake WhatsApp server | Echo race, delivery statuses, window-expired template path |
| LLM evals | 30 to 50 scripted conversations per niche checking reply accuracy and extraction fields |
| Pilot soak | 7 days with 3 pilot clients; zero messages sent during a lock |

## 14. Risks and Open Decisions

| # | Item | Decision or mitigation |
| --- | --- | --- |
| D1 | Follow-up timing vs the 24-hour window | Schedule follow-up 1 inside the window (default 22 h, configurable); follow-up 2 uses an approved template. Update SRS FR-030 and FR-031 to match |
| D2 | Owner brief outside the window | Use an approved utility template; add to the template approval list |
| D3 | Echo availability for each client's number | Verify during onboarding; fall back to `/pause` and the admin inbox |
| D4 | Neon auto-suspend and sleeping hosts | Keep the database and the app always warm for real clients |
| D5 | Upstash per-command billing | Limit Redis to locks and rate limits; never poll |
| D6 | Client onboarding effort (own Meta app, webhook URL) | White-glove setup for the first 10 clients; consider Tech Provider later |
| D7 | Prompt injection through lead messages | Treat lead text as data, validate every output, never let the model change locks or settings |

## 15. Build Order

| Days | Deliverable |
| --- | --- |
| 1 to 2 | Go skeleton, migrations, webhook handler with signature check and idempotent persist, Cloudflare Tunnel |
| 3 to 4 | Claude provider, qualifier flow, extraction schema, takeover lock with echo classifier and `/pause` |
| 5 to 6 | River follow-up jobs, Sheets sync, nightly brief, kill switch |
| 7 | Admin panel basics, 45-second demo recording |

## 16. Approval

| Role | Name | Signature | Date |
| --- | --- | --- | --- |
| Product Owner |  |  |  |
| Technical Lead |  |  |  |
