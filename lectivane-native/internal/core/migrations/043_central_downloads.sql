-- Keep sponsorship for reader management and library delivery independent
-- from permission to run a private download service.
ALTER TABLE community_managers ADD COLUMN private_downloads INTEGER NOT NULL DEFAULT 0 CHECK(private_downloads IN(0,1));
-- Keep approved groups isolated, including suspended services. Pending
-- configurations have never been approved and still need explicit consent.
UPDATE community_managers SET private_downloads=1 WHERE user_id IN
 (SELECT manager FROM manager_resources WHERE state IN ('active','suspended'));
DELETE FROM legacy_downloads;
DROP VIEW acquisition_access;
CREATE VIEW acquisition_access AS
WITH links AS (
 SELECT u.id AS uid,u.enabled AS active,o.user_id AS owner,
 CASE WHEN o.user_id IS NULL OR o.user_id=u.id THEN 0
 WHEN m.user_id IS NOT NULL THEN u.id
 WHEN s.id IS NOT NULL THEN CASE WHEN s.retired OR NOT s.approved THEN -1 ELSE s.manager END
 WHEN l.provider IS NOT NULL THEN o.user_id
 WHEN p.manager IS NOT NULL THEN CASE WHEN p.accepted THEN p.manager ELSE -1 END
 ELSE -1 END AS sponsor,
 s.retired OR NOT s.approved AS unavailable
 FROM users u LEFT JOIN instance_owner o ON 1
 LEFT JOIN community_managers m ON m.user_id=u.id
 LEFT JOIN library_accounts l ON l.user_id=u.id
 LEFT JOIN community_servers s ON s.id=l.provider
 LEFT JOIN sponsorship p ON p.user_id=u.id
)
SELECT uid,sponsor,owner,CASE
 WHEN NOT active OR unavailable THEN -1
 WHEN sponsor<=0 OR sponsor=owner THEN 0
 WHEN h.enabled IS NOT 1 OR n.user_id IS NULL THEN -1
 WHEN n.private_downloads THEN sponsor ELSE 0 END AS responsible
FROM links LEFT JOIN community_managers n ON n.user_id=sponsor
LEFT JOIN users h ON h.id=n.user_id;

-- Never send a saved selection or an existing transfer to a different client.
UPDATE requests SET responsible=0,resource_revision=0
WHERE status='pending' AND source IS NULL AND responsible<>0
 AND user_id IN (SELECT uid FROM acquisition_access WHERE responsible=0)
 AND NOT EXISTS(SELECT 1 FROM proposals p WHERE p.request_id=requests.id);
