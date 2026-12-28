package core

import "context"

// All inputs have already been filtered to the current account. In particular
// an owner must not learn the number of offers in a manager's private inbox.
func navigationTotals(u user, issues []M, community M) M {
	open, working, archived := 0, 0, 0
	manage := u.Admin == 1
	for _, issue := range issues {
		manage = manage || yes(issue["delegated"])
		switch {
		case number(issue["purgeAt"]) > 0:
			archived++
		case issue["status"] == "open":
			open++
		case issue["status"] == "working":
			working++
		}
	}
	counts := M{"issues": open + working, "issueTabs": M{"open": open, "archived": archived, "manage": manage}}
	if community == nil || !among(u.Role, "owner", "manager") {
		return counts
	}
	reviews := len(asList(community["reviews"])) + len(asList(community["plexRequests"]))
	if u.Role == "owner" {
		for _, key := range []string{"servers", "identities"} {
			for _, row := range asList(community[key]) {
				if !yes(obj(row)["approved"]) {
					reviews++
				}
			}
		}
	}
	for _, row := range asList(community["fileReviews"]) {
		if obj(row)["state"] == "pending" {
			reviews++
		}
	}
	offers := 0
	for _, row := range asList(community["deliveries"]) {
		if obj(row)["status"] == "offered" {
			offers++
		}
	}
	counts["community"] = reviews
	counts["imports"] = offers
	return counts
}

// The first section determines where the connector is listed in the overview.
// A search service with its own downloader also appears in the clients tab.
func serviceSections(s M) []string {
	switch str(s, "id") {
	case "torrent", "usenet", "irc":
		return []string{"clients"}
	case "soulseek", "webshare":
		return []string{"sources", "clients"}
	}
	switch str(s, "group") {
	case "Bibliothèques":
		return []string{"libraries"}
	case "Sources":
		return []string{"sources"}
	default:
		return []string{"metadata"}
	}
}

func adminOverview(services, users, destinations []M) M {
	active := map[string][]string{}
	accounts, enabledCount := 0, 0
	for _, u := range users {
		if yes(u["enabled"]) {
			accounts++
		}
	}
	var deadline int64
	var next string
	var problems []string
	for _, s := range services {
		sections := serviceSections(s)
		s["sections"] = sections
		if !yes(obj(s["config"])["enabled"]) {
			continue
		}
		enabledCount++
		for _, key := range sections {
			active[key] = append(active[key], str(s, "name"))
		}
		if str(s, "problem") != "" && !yes(s["syncing"]) {
			problems = append(problems, str(s, "id"))
		}
		when := number(s["nextSync"])
		if sections[0] == "libraries" && when > 0 && (deadline == 0 || when < deadline) {
			next, deadline = str(s, "id"), when
		}
	}
	for _, d := range destinations {
		if yes(d["enabled"]) {
			active["imports"] = append(active["imports"], str(d, "id"))
		}
	}
	return M{"accounts": accounts, "enabled": enabledCount, "next": next, "problems": problems, "active": active}
}

// One grouped count for the built-in connectors, irrespective of how many
// additional servers and personal collections are in the same catalogue.
func (a *App) inventoryCounts(ctx context.Context) (map[string]int64, error) {
	rows, err := a.query(ctx, `SELECT origin, count(DISTINCT book_id) AS n FROM library
  WHERE origin IN (SELECT value FROM json_each(?)) GROUP BY origin`, encoded(defs.Libraries))
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, r := range rows {
		counts[str(r, "origin")] = number(r["n"])
	}
	return counts, nil
}
