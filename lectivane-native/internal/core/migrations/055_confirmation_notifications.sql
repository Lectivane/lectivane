-- Existing requests appear once in the responsible person's inbox. No mail or
-- webhook is sent retroactively. A review disappears when its source changes.
ALTER TABLE community_servers ADD COLUMN proposed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE manager_handoffs ADD COLUMN proposed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE sponsorship ADD COLUMN proposed_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE manager_resources ADD COLUMN proposed_at INTEGER NOT NULL DEFAULT 0;
UPDATE community_servers SET proposed_at=CAST(unixepoch('subsec')*1000 AS INTEGER) WHERE NOT approved AND NOT retired;
UPDATE manager_handoffs SET proposed_at=CAST(unixepoch('subsec')*1000 AS INTEGER);
UPDATE sponsorship SET proposed_at=CAST(unixepoch('subsec')*1000 AS INTEGER) WHERE NOT accepted;
UPDATE manager_resources SET proposed_at=CAST(unixepoch('subsec')*1000 AS INTEGER) WHERE state='pending';

-- Only pending actions, never connection settings or credentials.
CREATE VIEW notification_reviews(event,ref,recipient,title,updated,expires) AS
 SELECT CASE WHEN s.provider='plex' THEN 'plex_proposed' ELSE 'library_proposed' END,
 s.id,o.user_id,s.label,s.proposed_at,NULL FROM community_servers s CROSS JOIN instance_owner o
 WHERE NOT s.retired AND NOT s.approved
 UNION ALL
 SELECT 'transfer_proposed',h.server,h.recipient,s.label,h.proposed_at,NULL
 FROM manager_handoffs h JOIN community_servers s ON s.id=h.server AND h.revision=s.revision
 WHERE s.approved AND NOT s.retired AND s.provider<>'plex'
 UNION ALL
 SELECT 'services_proposed',cast(r.manager AS TEXT),o.user_id,u.name,r.proposed_at,NULL
 FROM manager_resources r JOIN community_managers m ON m.user_id=r.manager
 JOIN users u ON u.id=m.user_id CROSS JOIN instance_owner o
 WHERE m.private_downloads AND r.state='pending'
 UNION ALL
 SELECT 'reader_proposed',cast(p.user_id AS TEXT),p.manager,u.name,p.proposed_at,NULL
 FROM sponsorship p JOIN users u ON u.id=p.user_id WHERE NOT p.accepted AND u.admin=0 AND u.id>0
 AND u.id NOT IN(SELECT user_id FROM library_accounts UNION SELECT user_id FROM community_managers
 UNION SELECT user_id FROM oidc_identities WHERE managed=1)
 UNION ALL
 SELECT 'plex_requested',p.id,s.manager,s.label,p.expires-604800000,p.expires
 FROM plex_requests p JOIN community_servers s ON s.id=p.source
 WHERE s.approved AND NOT s.retired AND s.provider='plex'
 UNION ALL
 SELECT 'file_requested',cast(f.id AS TEXT),s.manager,s.label,f.expires-604800000,f.expires
 FROM community_file_requests f JOIN community_servers s ON s.id=f.origin
 WHERE s.approved AND NOT s.retired AND f.state='pending';
