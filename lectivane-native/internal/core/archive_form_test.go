package core

import (
	"context"
	"strings"
	"testing"
)

func checkArchiveEditor(t *testing.T, a *App, group, server string) {
	t.Helper()
	const path = "forms/archives"
	call(t, a, "Alice", path, nil, 403)
	body := str(call(t, a, "Admin", path, nil, 200), "html")
	if strings.Contains(body, server) || !strings.Contains(body, `name="`+group+`"`) || !strings.Contains(body, `value="manga" selected`) {
		t.Fatal("unsafe or missing group")
	}
	_, tail, ok := strings.Cut(body, `name="revision" value="`)
	revision, _, _ := strings.Cut(tail, `"`)
	if !ok || len(revision) != 64 {
		t.Fatal("missing revision")
	}
	fields := M{"revision": revision, group: "audio"}
	request := M{"fields": fields}
	call(t, a, "Admin", "archive-labels", request, 400)
	fields[group] = "bd"
	call(t, a, "Alice", "archive-labels", request, 403)
	call(t, a, "Admin", "archive-labels", request, 200)
	fields[group] = ""
	call(t, a, "Admin", "archive-labels", request, 409)
	if a.config("archiveLabels")[group] != "bd" {
		t.Fatal("stale form overwrote current choice")
	}
	call(t, a, "Admin", "archive-labels", M{"labels": M{group: "manga"}}, 200)
}

func TestArchiveGroupingAndEscaping(t *testing.T) {
	id := digest("server:series")
	legacy := digest("server:")
	isolated := digest("server:book:title")
	row := func(key, series, provider string) M {
		return M{"origin": provider, "book": M{"archiveGroup": key, "seriesName": series, "archiveLegacyGroup": legacy, "provider": provider}}
	}
	data := []byte(encoded([]M{row(id, "<script>", "Komga"), row(id, "série", "Komga"), row(isolated, "Titre", "Grimmory"), row(digest("second:series"), "série", "Kavita"), row(digest("third:series"), "série", "BookOrbit"), row(`"><img>`, "intrus", "unknown"), {"book": M{"title": "Autre"}}}))
	groups, err := archiveGroups(t.Context(), data)
	if err != nil || len(groups) != 4 || groups[0].count != 2 {
		t.Fatalf("incorrect grouping %v", err)
	}
	p := panel{lang: "fr"}
	p.archiveChoices(groups, M{legacy: "manga", id: "bd"}, "version")
	body := p.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "intrus") || !strings.Contains(body, "2 notices") || strings.Count(body, `value="manga" selected`) != 3 || strings.Count(body, `value="bd" selected`) != 1 || strings.Index(body, "Grimmory") > strings.Index(body, "Komga") {
		t.Fatal("wrong grouping, fallback or escaping")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := archiveGroups(ctx, data); err == nil {
		t.Fatal("cancelled scan should stop")
	}
}
