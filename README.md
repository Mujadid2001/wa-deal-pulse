WhatsApp Deal-Recovery & CRM Auto-Logger

An AI-powered WhatsApp sales sidecar that replies to leads in 5 seconds, follows up silent leads, steps back when a human replies, logs leads to Google Sheets or a CRM webhook, and sends the owner a nightly brief.

Quick start:
  cp .env.example .env
  make run

Admin:
  Generate a password hash:
    go run ./cmd/hashpw <password>
    make hashpw PASSWORD=<password>

  Set these values in .env:
    ADMIN_EMAIL=you@example.com
    ADMIN_PASSWORD_HASH=<bcrypt hash from the command above>
    SESSION_SECRET=<long random secret>

  Set APP_ENV=production outside local development. The admin session cookie
  is marked Secure whenever APP_ENV is not development. Open /admin/login to
  sign in; the dashboard is at /admin.

LLM providers:
  LLM_MODE=fake keeps the built-in scripted provider for local demos.
  For a live provider, set LLM_MODE=live and choose LLM_PROVIDER:

    LLM_PROVIDER=claude
    ANTHROPIC_MODEL=claude-haiku-5-5

  Or use an OpenAI-compatible chat-completions endpoint:

    LLM_PROVIDER=openai-compatible
    LLM_BASE_URL=https://generativelanguage.googleapis.com/v1beta/openai
    LLM_MODEL=<model name supported by that endpoint>

  Save that provider's API key in the client's LLM key field in the admin UI.
  LLM_BASE_URL defaults to https://api.openai.com/v1 when omitted. Compatible
  endpoints must support function/tool calling. For example, Google's Gemini
  OpenAI compatibility documentation is at https://aistudio.google.com/docs/openai.
