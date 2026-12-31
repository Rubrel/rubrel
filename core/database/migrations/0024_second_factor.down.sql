ALTER TABLE roles DROP COLUMN second_factor;
ALTER TABLE sessions DROP COLUMN second_factor_at;
DROP TABLE sign_in_challenges;
DROP TABLE totp_factors;
-- Recovery codes that stood in for an authenticator app only have nothing left to stand in for.
DELETE FROM recovery_codes c WHERE NOT EXISTS (SELECT 1 FROM passkeys p WHERE p.user_id = c.user_id);
