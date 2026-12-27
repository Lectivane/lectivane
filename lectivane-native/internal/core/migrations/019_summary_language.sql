ALTER TABLE site_access ADD COLUMN summary_language TEXT NOT NULL DEFAULT 'fr'
    CHECK(summary_language IN ('fr','edition'));
