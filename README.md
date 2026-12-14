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
