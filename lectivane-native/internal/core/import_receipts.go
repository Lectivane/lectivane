package core

import (
	"context"
	"database/sql"
	"maps"
	"slices"
)

// Calibre-Web returns its book ID after uploading. Komga exposes the exact
// published stem (including our request marker) and file size in its catalogue.
// Scope both to the server URL and file type in addition to the target in SQL.
func importReceipt(base, ext, reference string, size int64) string {
	if base == "" || reference == "" || ext == "" {
		return ""
	}
	return digest(encoded([]any{base, ext, reference, size}))
}

func missingCredit(name string) bool {
	return among(canonical(name), "", "auteur inconnu", "inconnu", "unknown", "unknown author")
}

// Only repair a missing credit on the Lectivane copy. Never use a title,
// request marker, or the bare placeholder OPDS UUID as evidence on its own.
func applyImportReceipts(ctx context.Context, tx *sql.Tx, target, base string, books []M) error {
	provider := connector(target)
	if !among(provider, "calibre", "komga") || base == "" {
		return nil
	}
	candidates := map[string]M{}
	for _, b := range books {
		files := asList(b["opdsFiles"])
		if len(files) != 1 || !missingCredit(str(b, "author")) {
			continue
		}
		file := obj(files[0])
		if str(file, "format") != "book" {
			continue
		}
		ref, size := str(b, "readerId"), int64(0)
		if provider == "komga" {
			ref, size = str(b, "title"), number(file["bytes"])
			if size <= 0 || !importTitle.MatchString(ref) {
				continue
			}
		} else if !numeric.MatchString(ref) {
			continue
		}
		proof := importReceipt(base, str(file, "ext"), ref, size)
		if _, found := candidates[proof]; found {
			candidates[proof] = nil
		} else {
			candidates[proof] = b
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	// Match the current inventory against the receipt index without loading
	// book metadata for the entire transfer history of the destination.
	proofs := slices.Collect(maps.Keys(candidates))
	rows, err := tx.QueryContext(ctx, `SELECT i.receipt,b.data,r.category FROM imports i
        JOIN requests r ON r.id=i.request_id JOIN books b ON b.id=r.book_id
        WHERE i.target=? AND i.receipt IN (SELECT value FROM json_each(?))
          AND i.status IN ('accepted','delivered','confirmed')
          AND r.status='done' AND r.format='book'`, target, encoded(proofs))
	if err != nil {
		return err
	}
	defer rows.Close()
	matches := map[string]deliveredCopy{}
	for rows.Next() {
		var receipt, data, kind string
		if err := rows.Scan(&receipt, &data, &kind); err != nil {
			return err
		}
		if candidates[receipt] == nil {
			continue
		}
		if _, found := matches[receipt]; found {
			matches[receipt] = deliveredCopy{}
			continue
		}
		matches[receipt] = deliveredCopy{decode(data), "book", kind}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for proof, copy := range matches {
		b, source := candidates[proof], copy.book
		if source == nil || missingCredit(str(source, "author")) {
			continue
		}
		title := str(b, "title")
		if parts := importTitle.FindStringSubmatch(title); parts != nil {
			title = parts[1]
		}
		author, want := str(source, "author"), str(source, "title")
		if want == "" || !among(canonical(title), canonical(want), canonical(author+" - "+want)) {
			continue
		}
		if incompatibleCopy(b, source, copy.kind) {
			continue
		}
		b["title"], b["author"] = want, author
	}
	return nil
}
