-- +goose Up
CREATE TABLE clients (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL,
    plan text NOT NULL DEFAULT 'starter' CHECK (plan IN ('starter', 'growth')),
    timezone text NOT NULL DEFAULT 'UTC',
    business_hours jsonb NOT NULL DEFAULT '{"start":"09:00","end":"18:00","days":[1,2,3,4,5,6]}'::jsonb,
    brief_time text NOT NULL DEFAULT '20:00',
    sheet_id text,
    sheet_tab text NOT NULL DEFAULT 'Leads',
    crm_webhook_url text,
    crm_webhook_secret text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE whatsapp_numbers (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id uuid NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
    phone_number_id text NOT NULL UNIQUE,
    display_phone text,
    webhook_token text NOT NULL UNIQUE,
    verify_token text NOT NULL,
    owner_phone text,
    kill_switch boolean NOT NULL DEFAULT false,
    coexistence boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE client_secrets (
    client_id uuid NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('wa_token', 'wa_app_secret', 'llm_key')),
    ciphertext bytea NOT NULL,
    key_version int NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (client_id, kind)
);

CREATE TABLE knowledge_bases (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id uuid NOT NULL UNIQUE REFERENCES clients (id) ON DELETE CASCADE,
    faq text NOT NULL DEFAULT '',
    pricing text NOT NULL DEFAULT '',
    services text NOT NULL DEFAULT '',
    tone text NOT NULL DEFAULT '',
    booking_link text NOT NULL DEFAULT '',
    qualifying_questions jsonb NOT NULL DEFAULT '["service","budget","timeline"]'::jsonb,
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE leads (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id uuid NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
    number_id uuid NOT NULL REFERENCES whatsapp_numbers (id) ON DELETE CASCADE,
    phone text NOT NULL,
    name text,
    service_needed text,
    budget text,
    urgency text CHECK (urgency IN ('low', 'medium', 'high')),
    status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'qualifying', 'qualified', 'booked', 'human_active', 'follow_up_sent', 'cold', 'opted_out', 'needs_review')),
    score text NOT NULL DEFAULT 'cold' CHECK (score IN ('hot', 'warm', 'cold')),
    sheet_row int NOT NULL DEFAULT 0,
    last_inbound_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (client_id, phone)
);

CREATE TABLE conversations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lead_id uuid NOT NULL UNIQUE REFERENCES leads (id) ON DELETE CASCADE,
    takeover_until timestamptz,
    opted_out boolean NOT NULL DEFAULT false,
    last_inbound_at timestamptz,
    last_outbound_at timestamptz,
    window_expires_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE messages (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id uuid NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    direction text NOT NULL CHECK (direction IN ('in', 'out')),
    sender_type text NOT NULL CHECK (sender_type IN ('lead', 'ai', 'human')),
    msg_type text NOT NULL DEFAULT 'text',
    body text NOT NULL DEFAULT '',
    wa_message_id text UNIQUE,
    delivery_status text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE follow_ups (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lead_id uuid NOT NULL REFERENCES leads (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('first', 'final')),
    anchor timestamptz NOT NULL,
    scheduled_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'sent', 'skipped')),
    skip_reason text,
    sent_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sync_logs (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    lead_id uuid NOT NULL REFERENCES leads (id) ON DELETE CASCADE,
    target text NOT NULL CHECK (target IN ('sheets', 'crm')),
    status text NOT NULL CHECK (status IN ('ok', 'failed')),
    attempts int NOT NULL DEFAULT 1,
    error text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    client_id uuid NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
    type text NOT NULL,
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX messages_conversation_id_created_at_idx ON messages (conversation_id, created_at);
CREATE INDEX leads_client_id_status_last_inbound_at_idx ON leads (client_id, status, last_inbound_at);
CREATE INDEX follow_ups_status_scheduled_at_idx ON follow_ups (status, scheduled_at);
CREATE INDEX follow_ups_lead_id_idx ON follow_ups (lead_id);

-- +goose Down
DROP TABLE IF EXISTS audit_events;
DROP TABLE IF EXISTS sync_logs;
DROP TABLE IF EXISTS follow_ups;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS leads;
DROP TABLE IF EXISTS knowledge_bases;
DROP TABLE IF EXISTS client_secrets;
DROP TABLE IF EXISTS whatsapp_numbers;
DROP TABLE IF EXISTS clients;
