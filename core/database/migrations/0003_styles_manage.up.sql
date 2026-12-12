-- The permission that guards custom style values and additional CSS classes (ADR 0042, amending
-- ADR 0013). The technical administrator is unrestricted and already has it; the site administrator
-- receives it here. The managing editor, the editor and the AI agent do not.
INSERT INTO permissions (role_id, permission, scope)
SELECT r.id, 'styles.manage', 'all'
FROM roles r
WHERE r.handle = 'site_admin'
ON CONFLICT DO NOTHING;
