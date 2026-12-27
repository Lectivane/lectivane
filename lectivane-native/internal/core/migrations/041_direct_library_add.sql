-- Owner opt-in per manager. Existing proposals and server permissions stay unchanged.
ALTER TABLE community_managers ADD COLUMN direct_library_add INTEGER NOT NULL DEFAULT 0 CHECK(direct_library_add IN (0,1));
