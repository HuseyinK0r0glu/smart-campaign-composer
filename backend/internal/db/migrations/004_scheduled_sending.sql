-- scheduled: approved, and a worker starts it at scheduled_at.
-- draft -> scheduled -> sending ; scheduled -> draft when cancelled or not startable
ALTER TABLE campaigns DROP CONSTRAINT campaigns_status_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_status_check
    CHECK (status IN ('composing', 'draft', 'needs_input', 'failed', 'scheduled', 'sending', 'completed'));

ALTER TABLE campaigns
    ADD scheduled_at  timestamptz, -- null: sent right after approval
    ADD started_at    timestamptz, -- when the messages were queued
    ADD start_problem text CHECK (start_problem IN ('nobody', 'content')), -- why the last scheduled start did not happen
    ADD CONSTRAINT campaigns_scheduled_time CHECK (status <> 'scheduled' OR scheduled_at IS NOT NULL);
UPDATE campaigns SET started_at = approved_at;
CREATE INDEX campaigns_due ON campaigns (scheduled_at) WHERE status = 'scheduled';
