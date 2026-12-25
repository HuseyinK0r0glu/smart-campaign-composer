CREATE TABLE users (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    first_name         text NOT NULL,
    last_name          text NOT NULL,
    email              text NOT NULL UNIQUE,
    phone              text NOT NULL UNIQUE,
    city               text NOT NULL,
    gender             text NOT NULL CHECK (gender IN ('female', 'male')),
    birth_date         date NOT NULL,
    sms_consent        boolean NOT NULL,
    email_consent      boolean NOT NULL,
    consent_updated_at timestamptz NOT NULL DEFAULT now(),
    created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_city ON users (city);

CREATE TABLE events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type        text NOT NULL CHECK (type IN ('visit', 'add_to_cart', 'purchase')),
    category    text NOT NULL,
    amount      numeric(12, 2) NOT NULL DEFAULT 0,
    occurred_at timestamptz NOT NULL
);
CREATE INDEX events_lookup ON events (user_id, type, occurred_at);

CREATE TABLE campaigns (
    id            uuid PRIMARY KEY,
    brief         text NOT NULL,
    -- composing -> draft | needs_input | failed ; draft -> sending -> completed
    status        text NOT NULL CHECK (status IN ('composing', 'draft', 'needs_input', 'failed', 'sending', 'completed')),
    llm           text NOT NULL,
    message       text NOT NULL DEFAULT '',
    analysis      jsonb,
    channels      text[] NOT NULL DEFAULT '{}',
    sms_body      text NOT NULL DEFAULT '',
    email_subject text NOT NULL DEFAULT '',
    email_body    text NOT NULL DEFAULT '',
    -- links a person typed in; any other link must come from the brief
    added_links   text[] NOT NULL DEFAULT '{}',
    -- bumped on every edit; approval names the version the approver saw
    version       integer NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    approved_at   timestamptz,
    completed_at  timestamptz
);
CREATE INDEX campaigns_recent ON campaigns (created_at DESC);

-- One row per recipient and channel. This table is also the send queue.
CREATE TABLE messages (
    id                  uuid PRIMARY KEY, -- also the provider idempotency key
    campaign_id         uuid NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    user_id             bigint NOT NULL REFERENCES users (id),
    channel             text NOT NULL CHECK (channel IN ('sms', 'email')),
    recipient           text NOT NULL,
    subject             text NOT NULL,
    body                text NOT NULL,
    status              text NOT NULL DEFAULT 'queued'
                        CHECK (status IN ('queued', 'sending', 'sent', 'failed', 'skipped', 'unknown')),
    attempts            integer NOT NULL DEFAULT 0, -- attempts that used up retry budget
    throttles           integer NOT NULL DEFAULT 0, -- 429 responses, budgeted separately
    ambiguous           boolean NOT NULL DEFAULT false, -- an attempt ended without a definite answer
    -- queued: earliest next attempt. sending: lease expiry, after which another worker may take over.
    due_at              timestamptz NOT NULL DEFAULT now(),
    lease               uuid,
    provider_message_id text,
    last_error          text NOT NULL DEFAULT '',
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, user_id, channel)
);
CREATE INDEX messages_due ON messages (channel, due_at) WHERE status IN ('queued', 'sending');
CREATE INDEX messages_campaign ON messages (campaign_id, status);
CREATE INDEX messages_user_open ON messages (user_id, channel) WHERE status = 'queued';

-- Audit log of every request made to the provider.
CREATE TABLE send_attempts (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    message_id  uuid NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    campaign_id uuid NOT NULL,
    channel     text NOT NULL,
    started_at  timestamptz NOT NULL DEFAULT clock_timestamp(),
    outcome     text NOT NULL DEFAULT 'in_flight',
    detail      text NOT NULL DEFAULT ''
);
CREATE INDEX send_attempts_rate ON send_attempts (campaign_id, started_at);
CREATE INDEX send_attempts_message ON send_attempts (message_id);

-- Shared send-rate state; one row per channel, used by all workers.
CREATE TABLE channel_limits (
    channel      text PRIMARY KEY,
    next_slot    timestamptz NOT NULL DEFAULT now(),
    paused_until timestamptz NOT NULL DEFAULT now()
);
INSERT INTO channel_limits (channel) VALUES ('sms'), ('email');
