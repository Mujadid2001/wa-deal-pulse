# Deployment Guide

Deploy the app as one always-on Docker service on Railway or Render. The same
process serves the webhooks, admin UI, and River workers, so it must stay awake.

## Prerequisites

- A GitHub repository containing this project.
- A Neon PostgreSQL project. Copy the **pooled** connection string (its host
  contains `-pooler`) and ensure it ends with `sslmode=require`.
- An Upstash Redis database. Copy its TLS URL, which starts with `rediss://`.
- A generated admin password hash:
  `go run ./cmd/hashpw 'choose-a-strong-password'`.
- A generated master key: `openssl rand -base64 32`.
- A generated session secret: `openssl rand -hex 32`.
- The base64-encoded Google service account JSON if Google Sheets is used:
  `base64 -w0 service-account.json`.

## Environment variables

Set every variable below in the hosting provider's environment/variables panel.
Values marked **Secret** must use the provider's secret variable feature and must
never be committed or put in the Docker image.

| Variable | Meaning | Example | Secret |
| --- | --- | --- | --- |
| `APP_ENV` | Runtime mode. Use `production`; enables JSON logs, strict validation, and the production migration default. | `production` | No |
| `PORT` | TCP port the HTTP server listens on. Railway and Render inject this; the app binds `:PORT`. | `8080` | No |
| `HTTP_ADDR` | Local/container listen address override. `PORT` takes precedence when set. | `:8080` | No |
| `PUBLIC_BASE_URL` | Public HTTPS URL of the deployed service. | `https://wa-deal-pulse.up.railway.app` | No |
| `DATABASE_URL` | Neon pooled Postgres connection string with `sslmode=require`. | `postgres://user:pass@ep-xxx-pooler.us-east-2.aws.neon.tech/neondb?sslmode=require` | **Secret** |
| `REDIS_URL` | Upstash TLS Redis URL (`rediss://`). Redis is a cache and may be down. | `rediss://default:pass@usw1-xxx.upstash.io:6379` | **Secret** |
| `MASTER_KEY` | Base64-encoded 32-byte AES key for encrypted client secrets. | `MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=` | **Secret** |
| `SESSION_SECRET` | Random secret used to sign admin session cookies. | `replace-with-openssl-rand-hex-32` | **Secret** |
| `ADMIN_EMAIL` | Email address for the admin UI login. | `owner@example.com` | No |
| `ADMIN_PASSWORD_HASH` | Bcrypt hash of the admin password from `cmd/hashpw`. | `$2a$12$...` | **Secret** |
| `LLM_MODE` | LLM implementation. Must be `live` in production. | `live` | No |
| `WA_MODE` | WhatsApp implementation. Must be `live` in production. | `live` | No |
| `SHEETS_MODE` | Sheets implementation. Must be `live` in production. | `live` | No |
| `ANTHROPIC_MODEL` | Primary Claude model ID. | `claude-haiku-5-5` | No |
| `ANTHROPIC_FALLBACK_MODEL` | Fallback Claude model ID. | `claude-sonnet-5-5` | No |
| `WA_GRAPH_VERSION` | WhatsApp Cloud API Graph version. | `v23.0` | No |
| `GOOGLE_SA_JSON_B64` | Base64-encoded Google service account JSON for Sheets. | `eyJ0eXBlIjoic2VydmljZV9hY2NvdW50In0=` | **Secret** |
| `FIRST_FOLLOWUP_HOURS` | Hours after the last message before the first automated follow-up. | `22` | No |
| `TAKEOVER_HOURS` | Hours a human takeover remains active. | `24` | No |
| `WA_TEMPLATE_FOLLOWUP` | Approved WhatsApp template name for the final follow-up. | `followup_nudge` | No |
| `WA_TEMPLATE_BRIEF` | Approved WhatsApp template name for the nightly brief. | `daily_brief` | No |
| `LLM_FALLBACK_TEXT` | Safe reply when the LLM provider fails. | `Thanks for your message! A team member will reply shortly.` | No |
| `RUN_MIGRATIONS` | Run embedded goose and River migrations during `serve` startup. Defaults to `true` when `APP_ENV=production`, otherwise `false`. | `true` | No |
| `TEST_DATABASE_URL` | Test-suite only; not needed in production. | `postgres://dev:dev@localhost:5432/dealrecover_test?sslmode=disable` | No |
| `TEST_REDIS_URL` | Test-suite only; not needed in production. | `redis://localhost:6379/1` | No |

Provider-injected `PORT` does not need to be added manually. `GIT_COMMIT` is a
Docker **build argument**, not a runtime variable; it defaults to `dev`. Pass
`--build-arg GIT_COMMIT=<git-sha>` during a manual build to expose that commit at
`/version`. CI passes the commit automatically.

Client WhatsApp/Anthropic credentials are stored encrypted in the database's
`client_secrets` table, not in these environment variables.

## Migrations and health checks

- `app serve` runs migrations automatically at startup when `RUN_MIGRATIONS=true`.
  In `APP_ENV=production` this is the default, so every deploy migrates before
  connecting and serving. Set `RUN_MIGRATIONS=false` only if migrations are run
  separately with `app migrate`.
- The server listens on `PORT` (Railway and Render provide it automatically).
- Set the platform health check path to `/healthz`. `/readyz` additionally checks
  Postgres and Redis, returning 200 degraded when only Redis is unavailable.

## Railway

1. Push this repository to GitHub and sign in to Railway.
2. Create a project with **New Project → Deploy from GitHub repo**, choose this
   repository, and deploy the `main` branch. Railway detects the root
   `Dockerfile`; if configuring manually set the Dockerfile path to `Dockerfile`
   and the build/root directory to the repository root.
3. Choose a paid always-on Railway plan (Hobby or Pro). Do not use a sleeping
   trial/free setup; disable app sleeping/serverless if shown in service
   settings so webhooks and scheduled jobs stay responsive.
4. Open the service's **Variables** tab and add every runtime variable from the
   table above (use **Raw Editor** for bulk paste). Mark all secret values as
   secrets. Set:
   - `APP_ENV=production`
   - `RUN_MIGRATIONS=true`
   - `DATABASE_URL` to the Neon **pooled** URL with `?sslmode=require`
   - `REDIS_URL` to the Upstash `rediss://` URL
   - `PUBLIC_BASE_URL` to the Railway service URL, for example
     `https://wa-deal-pulse-production.up.railway.app`
5. In **Settings → Deploy**, set the health check path to `/healthz`. Leave the
   port on automatic/Railway's injected `PORT`; the app reads `PORT`.
6. Deploy or redeploy. Once the assigned URL is known, confirm
   `PUBLIC_BASE_URL` matches it exactly (including `https://`).
7. Read logs in **Deployments → select a deployment → Deploy Logs** (or
   **Build Logs** for the image build). From the Railway CLI, run
   `railway logs`. Logs are JSON `slog` lines; startup migration success is
   logged as `migrations applied`.

## Render

1. Push this repository to GitHub and sign in to Render.
2. Click **New + → Web Service**, connect the GitHub repository, and select the
   `main` branch.
3. Set **Runtime** to Docker, **Dockerfile Path** to `./Dockerfile`, and the
   build context/root directory to the repository root.
4. Select a paid **always-on** instance type (Starter or higher). Never choose
   the Free instance type, which spins down after inactivity.
5. Under **Environment**, add every runtime variable from the table above,
   marking all secret values as secrets. Set:
   - `APP_ENV=production`
   - `RUN_MIGRATIONS=true`
   - `DATABASE_URL` to the Neon **pooled** URL with `?sslmode=require`
   - `REDIS_URL` to the Upstash `rediss://` URL
   - `PUBLIC_BASE_URL` to the Render service URL, for example
     `https://wa-deal-pulse.onrender.com`
6. Set the **Health Check Path** to `/healthz`. Render injects `PORT`
   (typically `10000`); the app binds to it automatically.
7. Enable auto-deploy on pushes to `main` and deploy. After the first deploy,
   confirm `PUBLIC_BASE_URL` matches the final `https://<service>.onrender.com`
   URL and save changes to trigger a redeploy if needed.
8. Read logs in the Render dashboard under the service's **Logs** tab (live
   tail). Build output is shown in the deploy/events view. JSON `slog` output
   includes startup migration messages such as `migrations applied`.

## Neon cold starts

Neon can suspend an idle compute, and the first query after suspension incurs a
cold-start delay. That can consume a large part of the 5 second reply target
when a WhatsApp message arrives after an idle period. Do at least one of:

- **Turn off auto-suspend** for the Neon project/branch compute (available on
  paid plans) so the database remains warm.
- **Keep Neon warm** by running a cheap query such as `SELECT 1` against the
  pooled `DATABASE_URL` every 4 minutes (for example with a scheduled GitHub
  Actions workflow, cron-job.org, or a platform cron job). Keep the connection
  string in the scheduler's secret store. Four minutes is below Neon's typical
  five-minute idle suspend interval, keeping the compute active for the 5 second
  reply target.
