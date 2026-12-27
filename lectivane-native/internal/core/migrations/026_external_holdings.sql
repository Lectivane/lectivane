-- Earlier versions recorded an automatic local mark on completion even when
-- the only copy was with a download client. Preserve personal and manual
-- markings, real local files, synced catalogues, requests and all deliveries.
DELETE FROM library AS l
WHERE l.origin='local'
  AND EXISTS (
    SELECT 1 FROM requests r JOIN outputs o ON o.request_id=r.id
    WHERE r.book_id=l.book_id AND r.format=l.format AND r.status='done'
      AND coalesce(r.filename,'')=''
  )
  AND NOT EXISTS (
    SELECT 1 FROM requests r LEFT JOIN outputs o ON o.request_id=r.id
    WHERE r.book_id=l.book_id AND r.format=l.format AND r.status='done'
      AND (coalesce(r.filename,'')<>'' OR o.request_id IS NULL)
  );
