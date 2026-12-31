-- Without its column, a session opened at the provider would pass for one opened with a passkey.
DELETE FROM sessions WHERE identity_id IS NOT NULL;
DELETE FROM sign_in_challenges WHERE identity_id IS NOT NULL;
ALTER TABLE sign_in_challenges DROP CONSTRAINT sign_in_challenges_one_first_factor;
ALTER TABLE sign_in_challenges DROP COLUMN identity_id;
ALTER TABLE sign_in_challenges ADD CONSTRAINT sign_in_challenges_one_first_factor
    CHECK (num_nonnulls(token_id, password_id) = 1);
ALTER TABLE sessions DROP COLUMN identity_id;
DROP TABLE sso_requests;
DROP TABLE identities;
