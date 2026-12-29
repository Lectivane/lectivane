package core

import (
	"strings"
	"testing"
)

func TestReviewControlsScopedToOwner(t *testing.T) {
	a := communityApp(t)
	const path = "mcp/inbox"
	b := M{"view": "results", "controls": true}
	poll := M{"view": "progress"}
	for _, name := range []string{"Alice", "Lecteur"} {
		call(t, a, name, path, b, 403)
		call(t, a, name, path, poll, 403)
	}
	call(t, a, "Admin", path, poll, 403)
	if r := call(t, a, "Admin", path, M{"view": "results"}, 200); r["controls"] != nil {
		t.Fatal("filters retransmitted controls")
	}
	if err := a.exec(t.Context(), `INSERT INTO analysis_summary(singleton,data) VALUES(1,'{"finished":1000,"total":27,"added":23,"high":11}')`); err != nil {
		t.Fatal(err)
	}
	get := func() M { return obj(call(t, a, "Admin", path, b, 200)["controls"]) }
	local := get()
	if local["ai"] != nil || !strings.Contains(str(local, "local"), "<b>27</b>fiches examinées") || strings.Contains(str(local, "local"), "mcp-ai") || strings.Count(str(local, "local"), "mcp-analyze") != 3 {
		t.Fatal("missing local-only controls")
	}
	if err := a.exec(t.Context(), "INSERT INTO mcp_access(singleton,token_hash,proposals,online) VALUES(1,?,0,0)", digest(random())); err != nil {
		t.Fatal(err)
	}
	read := get()
	if !strings.Contains(str(read, "ai"), "consultation seule") || strings.Count(str(read, "ai"), " disabled") != 3 || read["ai-all"] != nil {
		t.Fatal("read-only access")
	}
	if err := a.exec(t.Context(), "UPDATE mcp_access SET proposals=1"); err != nil {
		t.Fatal(err)
	}
	active := get()
	if str(active, "ai-all") == "" || !strings.Contains(str(active, "ai-selection"), "disabled") || strings.Contains(str(active, "ai"), " disabled") || strings.Contains(str(active, "ai"), "<textarea") || !strings.Contains(str(active, "ai"), `aria-pressed="true"`) {
		t.Fatal("task permissions")
	}
	status := call(t, a, "Admin", path, poll, 200)
	if status["results"] != nil || status["controls"] != nil || !strings.Contains(str(status, "html"), "taskStatus") {
		t.Fatal("status response")
	}
}

func TestReviewControlsProgress(t *testing.T) {
	p := panel{lang: "fr"}
	task := M{"scope": "selection", "active": true, "processed": 2, "total": 4, "added": 1}
	p.reviewIntro(true, true, true, nil, task)
	if !strings.Contains(p.String(), "2 / 4") || strings.Count(p.String(), " disabled") != 3 || !strings.Contains(p.String(), "mcp-stop") {
		t.Fatal("running task")
	}
	p.Reset()
	p.reviewStatus(M{"failed": true})
	if !strings.Contains(p.String(), "interrompue") {
		t.Fatal("failed task")
	}
	p.Reset()
	p.reviewPickForm("missing", false, 0)
	if !strings.Contains(p.String(), "reviewTerm") || !strings.Contains(p.String(), "Vérifier localement") || strings.Contains(p.String(), "disabled") {
		t.Fatal("optional selection")
	}
}
