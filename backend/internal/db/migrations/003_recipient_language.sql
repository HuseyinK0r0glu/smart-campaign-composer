-- The language each user wants to be written to in. Turkish is the default,
-- because the users are in Türkiye. In databases that already hold the fake
-- users, every fifth one gets English: the same rule as in seed.go, so old and
-- new installations agree.
ALTER TABLE users ADD preferred_language text NOT NULL DEFAULT 'tr' CHECK (preferred_language IN ('tr', 'en'));
UPDATE users SET preferred_language = 'en' WHERE id % 5 = 0 AND email LIKE '%@example.com';

-- single: one language for everyone. recipient: each recipient's own language.
ALTER TABLE campaigns ADD language_mode text NOT NULL DEFAULT 'single' CHECK (language_mode IN ('single', 'recipient'));

-- A campaign now has one text per language: [{language, sms_body, email_subject, email_body}]
ALTER TABLE campaigns ADD texts jsonb NOT NULL DEFAULT '[]';
UPDATE campaigns SET texts = jsonb_build_array(jsonb_build_object(
    'language', COALESCE(NULLIF(analysis->>'language', ''), 'en'),
    'sms_body', sms_body, 'email_subject', email_subject, 'email_body', email_body))
WHERE status IN ('draft', 'sending', 'completed');
ALTER TABLE campaigns DROP sms_body, DROP email_subject, DROP email_body;

-- The language a message was written in.
ALTER TABLE messages ADD language text CHECK (language IN ('tr', 'en'));
UPDATE messages m SET language = COALESCE(NULLIF(c.analysis->>'language', ''), 'en') FROM campaigns c WHERE c.id = m.campaign_id;
ALTER TABLE messages ALTER language SET NOT NULL;
