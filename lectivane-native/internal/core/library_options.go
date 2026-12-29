package core

import "context"

// Resolve a short page of already ranked holdings. This only reads the local
// catalogue. Do not fetch a remote file until the reader picks an edition.
// Check access independently per copy, including grants on named servers.
const fileOptionsLimit = 12

func (a *App) fileOptions(ctx context.Context, u user, b M) (M, error) {
	format := str(b, "format")
	copies := asList(b["copies"])
	if !among(format, "book", "audio") || len(copies) == 0 || len(copies) > fileOptionsLimit {
		return nil, invalid
	}
	destinations := a.copyDestinations(ctx, u)
	files, choices := []M{}, []M{}
	unavailable := false
	seen := make(map[[2]string]bool, len(copies))
	for _, entry := range copies {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		copy := obj(entry)
		origin, id := str(copy, "origin"), str(copy, "id")
		key := [2]string{origin, id}
		if seen[key] {
			continue
		}
		seen[key] = true
		if origin != "local" && !libraryID(origin) {
			unavailable = true
			continue
		}
		options, err := a.libraryOptions(ctx, u, origin, id, format, destinations)
		if err != nil {
			unavailable = true
			continue
		}
		for _, row := range asList(options["files"]) {
			item := obj(row)
			item["params"] = M{"origin": origin, "id": id, "format": format, "ref": item["ref"]}
			delete(item, "ref")
			files = append(files, item)
		}
		if access := str(options, "access"); access != "" {
			choices = append(choices, M{"params": M{"origin": origin, "id": id, "format": format}, "access": access})
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return M{"files": files, "choices": choices, "unavailable": unavailable}, nil
}
