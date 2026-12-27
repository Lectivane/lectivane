-- Empty means that future changes to the instance default apply to this reader.
ALTER TABLE profiles ADD COLUMN ui_language TEXT NOT NULL DEFAULT ''
    CHECK (ui_language IN ('','fr','en','it','es','pt'));
