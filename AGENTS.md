# AGENTS.md - rules for any coding agent in this repo

## Product
WhatsApp AI sales sidecar. Replies to leads in 5 seconds, follows up silent leads, steps back when a human replies, logs leads to Google Sheets or a CRM webhook, and sends the owner a nightly brief. Specs: docs/SRS.md (what) and docs/SDD.md (how). Read ONLY the section your task names.

## Stack (locked, do not change)
Go + Gin. PostgreSQL via pgx v5 with hand-written SQL (no ORM, no sqlc). goose migrations. River (riverqueue) for jobs. Redis (go-redis v9) only for takeover locks and rate limits. Claude through plain net/http to the Anthropic Messages API behind the llm.Provider interface. WhatsApp Cloud API through plain net/http. Google Sheets API v4 with a service account. Admin UI = html/template + HTMX in the same binary. slog JSON logs.

## Layout
cmd/app (server + workers), cmd/simulate, cmd/seed, cmd/hashpw. One package per folder in internal/. Migrations live in internal/store/migrations.

## Working rules
1. Do ONLY the task in the prompt. No extra features. No refactors of unrelated files.
2. Read a file before editing it. Before using a library, check its real API with `go doc <import path>` or read its source under $(go env GOMODCACHE). Never invent function names. If unsure, write the simplest standard-library version.
3. Files under 300 lines, functions under 60 lines. context.Context is the first parameter. Wrap errors with %w. No panics in request or job paths.
4. Put interfaces where they are consumed (Sender, Provider, Locker, Limiter, Clock, Enqueuer) so everything is testable with fakes. Business logic gets time from the clock package, never from time.Now().
5. Every package has tests. Tests that need Postgres or Redis read TEST_DATABASE_URL or TEST_REDIS_URL and call t.Skip when unset.
6. Before finishing run `make check` and fix every failure. Never delete or weaken a test to make it pass.
7. Never log phone numbers, message bodies, tokens or API keys. Never commit secrets. Secrets stored in the database are encrypted with internal/crypto.
8. A new dependency is added with `go get` and named in your final reply.
9. If blocked after 3 honest attempts, STOP and report the exact error and what you tried. Never fake success. Never leave TODO stubs for required behaviour.
10. Finish every task with a git commit using the message from the prompt, then reply with: files changed, commands run with results, anything not done.

## Domain invariants (never violate)
- The AI never sends while a human takeover lock is active. Re-check immediately before every send.
- Inbound webhooks are idempotent: messages.wa_message_id is unique and duplicates are ignored.
- Opted-out leads are never messaged again.
- At most 2 automated follow-ups per lead; each follow-up re-validates state when it runs.
- The AI answers only from the client's knowledge base, asks one question per message, and never invents prices.
- Postgres is the source of truth. Redis is a cache and may be down.
- Every query is scoped by client_id.

## Deliberate deviations from the SDD
- sqlc is dropped (plain pgx).
- Human /pause and /resume commands are sent by the owner's phone to the business number, for example '/pause +923001234567'. They are not typed into the customer chat.
- Follow-up 1 is sent FIRST_FOLLOWUP_HOURS (default 22) after the lead's last message, inside the 24h window. The final follow-up at 72h uses an approved template.
