package core

import (
	"slices"
	"strings"
	"testing"
)

func TestRequestActionRoles(t *testing.T) {
	owner := user{ID: 1, Admin: 1}
	manager := user{ID: 3, Role: "manager"}
	reader := user{ID: 2}
	check := func(u user, fields M, want ...string) {
		t.Helper()
		r := combine(M{"user_id": 2, "responsible": 0, "format": "book", "status": "pending"}, fields)
		c := requestControls{viewer: u, centralized: true}
		c.apply(r, M{"book": "auto"}, nil, true, false)
		for _, k := range []string{"canCancel", "canClassify", "canRecover", "canReselect", "canDownload"} {
			if yes(r[k]) != slices.Contains(want, k) {
				t.Errorf("viewer %d row %v, unexpected %s", u.ID, fields, k)
			}
		}
	}
	check(reader, M{}, "canCancel")
	check(reader, M{"status": "waiting"})
	check(reader, M{"status": "waiting", "selection": "review"}, "canCancel")
	check(owner, M{"status": "waiting", "selection": "review"}, "canClassify", "canCancel")
	check(owner, M{"user_id": 1, "status": "waiting", "selection": "review"}, "canClassify", "canCancel", "canReselect")
	check(owner, M{"status": "running", "source": "web"}, "canCancel")
	check(owner, M{"status": "running", "source": "torrent"})
	check(owner, M{"status": "failed", "source": "torrent", "torrentClient": "transmission"}, "canClassify", "canCancel")
	check(owner, M{"status": "failed", "source": "torrent", "torrentClient": "transmission", "tracked": 1}, "canClassify", "canCancel", "canRecover")
	check(owner, M{"status": "failed", "source": "torrent", "selection": "review"}, "canClassify", "canCancel", "canRecover")
	check(manager, M{"status": "failed", "responsible": 3, "source": "torrent"}, "canCancel", "canRecover")
	check(manager, M{"status": "failed", "responsible": 4, "source": "torrent"})
	check(reader, M{"status": "done", "category": "review", "filename": "x.pdf"})
	check(owner, M{"status": "done", "category": "review", "filename": "x.pdf"}, "canDownload", "canClassify")
}

func TestRequestActionDeliveries(t *testing.T) {
	c := requestControls{viewer: user{ID: 1, Admin: 1}, mail: M{"enabled": true, "formats": []string{"book"}}, destinations: []M{
		{"id": "grimmory", "enabled": true, "formats": []string{"bd"}},
		{"id": "komga", "enabled": true, "formats": []string{"manga"}},
		{"id": "kavita", "enabled": false, "formats": []string{"bd", "manga"}},
	}}
	check := func(kind string, rules M, imports []M, enabled bool, target string, mail bool) {
		t.Helper()
		r := M{"user_id": 2, "format": "book", "status": "done", "filename": "collection.pdf", "category": kind}
		c.apply(r, rules, imports, enabled, true)
		if got := stringsOf(r["sendTargets"]); len(got) > 1 || len(got) == 1 && got[0] != target || len(got) == 0 && target != "" || yes(r["canMail"]) != mail {
			t.Errorf("unexpected delivery flags %v", r)
		}
		if len(imports) > 0 && imports[0]["status"] == "deferred" && (yes(r["canClassify"]) || yes(r["canDelete"])) {
			t.Error("busy delivery")
		}
	}
	check("bd", nil, nil, true, "grimmory", true)
	check("manga", nil, nil, true, "komga", true)
	check("bd", M{"book": "deny"}, nil, true, "", false)
	check("bd", M{"book": "deny", "bd": "request"}, nil, true, "grimmory", true)
	check("bd", nil, nil, false, "", false)
	check("bd", nil, []M{{"target": "grimmory", "status": "deferred"}}, true, "", true)
	check("bd", nil, []M{{"target": "grimmory", "status": "failed"}, {"target": "email", "status": "running"}}, true, "grimmory", false)
	c.viewer = user{ID: 2}
	check("bd", nil, nil, true, "", true)
	c.viewer = user{ID: 3, Role: "manager"}
	check("bd", nil, nil, true, "", false)
}

func TestRequestActionBookNotices(t *testing.T) {
	book := M{"id": "book"}
	base := M{"book": book, "format": "book", "status": "done", "external": 1}
	pack := M{"book": book, "format": "book", "status": "waiting", "packReview": true}
	pick := M{"canPickTorrent": true}
	for _, tc := range []struct {
		name string
		rows []M
		want []string
	}{
		{"action before notice", []M{pack, combine(base, pick)}, []string{"", "transfer"}},
		{"review before recovery", []M{combine(base, pick), combine(pack, pick)}, []string{"", "pack"}},
		{"newest eligible", []M{combine(base, pick), combine(base, pick)}, []string{"transfer", ""}},
		{"read only", []M{base, pack}, []string{"", "pack"}},
		{"separate formats", []M{combine(base, M{"format": "audio"}), pack}, []string{"transfer", "pack"}},
		{"hidden pack and local copy", []M{combine(pack, M{"packReview": nil}), combine(base, M{"filename": "volume.pdf"})}, []string{"", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := make([]M, len(tc.rows))
			for i, r := range tc.rows {
				rows[i] = combine(r)
			}
			markBookNotices(rows)
			for i, r := range rows {
				if str(r, "bookNotice") != tc.want[i] {
					t.Fatalf("row %d: want %q, got %v", i, tc.want[i], r["bookNotice"])
				}
			}
		})
	}
}

func TestRequestProgress(t *testing.T) {
	for _, tc := range []struct {
		label   string
		fields  M
		imports []M
		phase   string
		tabs    []string
		steps   M
	}{
		{"file review", M{"status": "waiting", "canChoose": true}, nil, "choose", []string{"accepted", "active", "waiting"}, M{"request": true, "transfer": false}},
		{"searching", M{"status": "waiting", "selection": "searching"}, nil, "searching", []string{"accepted", "active"}, M{"request": true, "transfer": false}},
		{"awaiting owner", M{"status": "pending", "unassigned": true, "mailWanted": true}, nil, "unassigned", nil, M{"request": false, "transfer": false, "mail": false}},
		{"oversize is not failure", nil, []M{{"target": "email", "status": "oversize"}, {"target": "kavita", "status": "confirmed"}}, "", []string{"accepted", "done"}, M{"request": true, "transfer": true, "library": true}},
		{"confirmed and pending", nil, []M{{"target": "kavita", "status": "confirmed"}, {"target": "grimmory", "status": "accepted"}}, "verifying", []string{"accepted", "active"}, M{"request": true, "transfer": true, "library": false}},
		{"queued and failed", nil, []M{{"target": "kavita", "status": "deferred"}, {"target": "email", "status": "failed"}}, "deliveryFailed", []string{"accepted", "active", "transferring", "failed"}, M{"request": true, "transfer": true, "library": false, "mail": false}},
		{"mail link with declined copy", nil, []M{{"target": "kavita", "status": "declined"}, {"target": "email", "status": "linked"}}, "", []string{"accepted", "done"}, M{"request": true, "transfer": true, "mail": true}},
		{"obtained without transfer", M{"filename": ""}, nil, "obtained", []string{"accepted", "done"}, nil},
		{"removed", M{"status": "cancelled"}, nil, "", nil, nil},
	} {
		t.Run(tc.label, func(t *testing.T) {
			r := combine(M{"status": "done", "filename": "copy.epub"}, tc.fields)
			deliverySummary(r, tc.imports).project(r, false)
			if str(r, "phase") != tc.phase || !slices.Equal(stringsOf(r["tabs"]), tc.tabs) || encoded(r["steps"]) != encoded(tc.steps) || yes(r["mailRequested"]) != yes(r["mailWanted"]) {
				t.Errorf("unexpected progress %v", r)
			}
		})
	}
}

func TestRequestImportDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		target, message, problem string
		help                     bool
	}{
		{"grimmory", "HTTP 404", "notFound", true},
		{"grimmory", "Service en échec HTTP 404", "", true},
		{"grimmory", "Échec (HTTP 413)", "tooLarge", true},
		{"grimmory", "HTTP 413 · 12 Mio", "", true},
		{"komga", "HTTP 413", "", false},
		{"komga", "Plusieurs livres", "retryLocal", false},
	} {
		row := M{"target": tc.target, "status": "failed", "error": tc.message}
		deliverySummary(M{"filename": "book.epub", "external": true}, []M{row})
		if str(row, "problem") != tc.problem || yes(row["importHelp"]) != tc.help || row["error"] != tc.message {
			t.Errorf("unexpected diagnostic %v", row)
		}
	}
}

func TestRequestCountsByRole(t *testing.T) {
	rows := []M{{"status": "pending"}, {"status": "pending"}, {"status": "waiting"}, {"status": "running"}, {"status": "queued"}, {"status": "failed"}, {"status": "rejected"}}
	for _, tc := range []struct {
		admin bool
		inbox int
	}{{true, 2}, {false, 5}} {
		got := requestTotals(rows, tc.admin)
		if got["pending"] != 2 || got["requests"] != tc.inbox || got["queue"] != 3 {
			t.Error(got)
		}
	}
}

func TestRequestMenuOrderAndScope(t *testing.T) {
	owner := user{ID: 1, Admin: 1}
	manager := user{ID: 3, Role: "manager"}
	reader := user{ID: 2}
	check := func(viewer user, fields M, priority bool, main, more []string) {
		t.Helper()
		r := combine(M{"user_id": 2, "status": "pending", "format": "book"}, fields)
		planRequestActions(viewer, r)
		menu, present := r["menu"].(requestMenu)
		if present != (priority || len(main)+len(more) > 0) || menu.Priority != priority || !slices.Equal(menu.Main, main) || !slices.Equal(menu.More, more) {
			t.Errorf("role %d %v: menu %+v", viewer.ID, fields, menu)
		}
	}
	check(reader, M{}, false, nil, nil)
	check(reader, M{"unassigned": true}, true, []string{"cancel"}, nil)
	check(reader, M{"status": "waiting", "canChoose": true, "canCancel": true}, false, []string{"selectFile", "cancel"}, nil)
	check(manager, M{"managerReview": true, "unassigned": true}, true, []string{"reject"}, nil)
	check(manager, M{"managerReview": true, "proposal": "local", "canPickTorrent": true}, true, []string{"checkPack", "examine"}, []string{"reject"})
	check(manager, M{"managerReview": true, "status": "failed", "canRecover": true, "canCancel": true}, true, []string{"search"}, []string{"recover", "cancelRequest"})
	check(owner, M{"canPickTorrent": true}, false, []string{"checkPack", "search"}, []string{"reject"})
	check(owner, M{"canClassify": true, "category": "review", "canCancel": true}, false, []string{"reject", "classify"}, []string{"cancelRequest"})
	check(owner, M{"book": M{"provisional": true, "seriesId": 2}}, false, []string{"findVolume"}, []string{"reject", "source"})
	check(owner, M{"status": "failed", "canRecover": true, "canCancel": true}, false, []string{"recover", "chooseSource"}, []string{"retry", "complete", "cancelRequest"})
	check(owner, M{"status": "waiting", "canPickTorrent": true, "packReview": true, "canReselect": true}, false, []string{"checkVolume", "reselect"}, []string{"alternateSource", "complete"})
	check(owner, M{"status": "done", "canPickTorrent": true, "phase": "deliveryFailed", "canClassify": true}, false, []string{"replaceVolume"}, []string{"reclassify"})
	check(owner, M{"status": "done", "filename": "Le port.pdf", "canDownload": true, "sendTargets": []string{"grimmory"}, "canMail": true, "canDelete": true}, false, []string{"download", "sendFile"}, []string{"sendMail", "deleteRequest"})
	check(owner, M{"status": "done", "external": true, "sendTargets": []string{"grimmory"}, "canMail": true}, false, []string{"sendMail", "sendFile"}, nil)
	check(reader, M{"status": "cancelled", "canDelete": true}, false, []string{"deleteCancelled"}, nil)
}

func TestRequestMenuMailDelivery(t *testing.T) {
	for _, tt := range []struct {
		status               string
		local, limited, link bool
		action, warning      string
	}{
		{"", true, false, false, "sendMail", ""},
		{"mailed", true, false, false, "resendMail", ""},
		{"oversize", true, true, false, "mailDisabled", "unsent"},
		{"oversize", true, true, true, "sendLink", "unsent"},
		{"linked", true, true, true, "resendLink", ""},
		{"linked", true, false, false, "resendMail", ""},
		{"", false, true, true, "mailDisabled", "limit"},
		{"queued", true, true, false, "", ""},
		{"running", true, true, false, "", ""},
	} {
		r := M{"status": "done", "canMail": !among(tt.status, "queued", "running"), "external": !tt.local, "recipientMailLink": tt.link,
			"imports": []M{{"target": "kavita", "status": "failed"}, {"target": "email", "status": tt.status}}}
		if tt.local {
			r["filename"] = "lecture.pdf"
		}
		if tt.limited {
			r["mailLimitMB"] = 1
		}
		planRequestActions(user{ID: 2}, r)
		menu, _ := r["menu"].(requestMenu)
		if strings.Join(menu.Main, ",") != tt.action || str(r, "mailWarning") != tt.warning {
			t.Errorf("%+v: menu %+v, warning %v", tt, menu, r["mailWarning"])
		}
	}
}

func TestRequestActionStateAndActivity(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	for _, who := range []string{"Admin", "Alice"} {
		for _, endpoint := range []string{"state", "activity"} {
			res := call(t, a, who, endpoint, nil, 200)
			row := obj(asList(res["requests"])[0])
			totals := obj(res["requestTotals"])
			if number(totals["requests"]) != 1 || number(totals["pending"]) != 1 || number(totals["queue"]) != 0 || (row["steps"] != nil) != (who == "Alice") {
				t.Fatalf("unexpected progress or totals for %s on %s", who, endpoint)
			}
			for _, key := range []string{"requestRules", "remote", "hasRecipient", "readerEnabled", "resource_revision", "responsible"} {
				if _, ok := row[key]; ok {
					t.Fatalf("%s leaked into %s", key, endpoint)
				}
			}
			want := []string{"cancel"}
			if who == "Admin" {
				want = []string{"search", "reject"}
			}
			if !slices.Equal(stringsOf(obj(row["menu"])["main"]), want) {
				t.Fatalf("incorrect menu for %s on %s: %v", who, endpoint, row["menu"])
			}
			if !yes(row["canCancel"]) || yes(row["canClassify"]) != (who == "Admin") {
				t.Fatalf("inconsistent action %s %s", who, endpoint)
			}
		}
	}
}
