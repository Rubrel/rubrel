-- Without its column, a session opened with a password would pass for one opened with a passkey.
DELETE FROM sessions WHERE password_id IS NOT NULL;
DELETE FROM sign_in_challenges WHERE password_id IS NOT NULL;
ALTER TABLE sign_in_challenges DROP COLUMN password_id;
ALTER TABLE sign_in_challenges ALTER COLUMN token_id SET NOT NULL;
ALTER TABLE sessions DROP COLUMN password_id;
DROP TABLE passwords;
DELETE FROM site_settings WHERE key = 'sign_in';
