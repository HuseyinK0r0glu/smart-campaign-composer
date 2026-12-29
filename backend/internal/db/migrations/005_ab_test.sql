-- With an A/B test, campaigns.texts holds two variants of every text.
ALTER TABLE campaigns ADD ab_test boolean NOT NULL DEFAULT false;
-- The variant a message was written from; empty without a test. The unique key
-- stays (campaign_id, user_id, channel): a person cannot get both.
ALTER TABLE messages ADD variant text NOT NULL DEFAULT '' CHECK (variant IN ('', 'a', 'b'));
