ALTER TABLE requests ADD COLUMN released_at INTEGER;

-- The cached public catalogue also depends on the category of local files
-- and on the delivery evidence behind names exported by Lectivane.
CREATE TRIGGER copy_delivery_insert AFTER INSERT ON imports
 WHEN NEW.target<>'email' AND NEW.status IN ('accepted','delivered','confirmed')
 BEGIN UPDATE library_versions SET revision=revision+1 WHERE origin=NEW.target; END;
CREATE TRIGGER copy_delivery_changed AFTER UPDATE OF status ON imports
 WHEN NEW.target<>'email' AND NEW.status<>OLD.status
 BEGIN UPDATE library_versions SET revision=revision+1 WHERE origin=NEW.target; END;
CREATE TRIGGER copy_delivery_delete AFTER DELETE ON imports
 WHEN OLD.target<>'email' AND OLD.status IN ('accepted','delivered','confirmed')
 BEGIN UPDATE library_versions SET revision=revision+1 WHERE origin=OLD.target; END;
CREATE TRIGGER copy_request_update AFTER UPDATE OF filename,category,book_id,status ON requests
 WHEN OLD.status='done' OR NEW.status='done'
 BEGIN UPDATE library_versions SET revision=revision+1 WHERE origin='local'; END;
CREATE TRIGGER copy_request_delete AFTER DELETE ON requests WHEN OLD.status='done'
 BEGIN UPDATE library_versions SET revision=revision+1 WHERE origin='local'; END;
