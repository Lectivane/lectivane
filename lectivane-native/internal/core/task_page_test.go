package core

import (
	"strings"
	"testing"
)

func TestTaskWindowPagingAndFocus(t *testing.T) {
	rows := make([]M, 3*taskPageSize+1)
	for i := range rows {
		status := "done"
		if i%2 == 0 {
			status = "pending"
		}
		rows[i] = sampleTask(i+1, status)
	}
	for _, tc := range []struct {
		queue                bool
		tab                  string
		page, focus          int64
		index, pages, length int
		first                int64
	}{
		{false, "all", 0, 0, 0, 4, 40, 1},
		{false, "all", 9223372036854775807, 0, 3, 4, 1, 121},
		{false, "all", -1, 87, 2, 4, 40, 81},
		{false, "pending", 0, 121, 1, 2, 21, 81},
		{true, "all", 0, 121, 0, 2, 40, 2},
		{true, "done", 1, 100, 1, 2, 20, 82},
		{true, "active", 1, 0, 0, 1, 0, 0},
	} {
		got, index, pages := taskWindow(rows, tc.queue, tc.tab, tc.page, tc.focus)
		if index != tc.index || pages != tc.pages || len(got) != tc.length || len(got) > 0 && number(got[0]["id"]) != tc.first {
			t.Errorf("%+v => %d/%d (%d)", tc, index, pages, len(got))
		}
	}
}

func TestTaskPageRoleAndDelivery(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	for _, endpoint := range []string{"state", "activity"} {
		for _, who := range []string{"Alice", "Admin", "Bob"} {
			result := call(t, a, who, endpoint+"?tasks=requests&filter=pending", nil, 200)
			task := obj(result["taskPage"])
			if number(task["account"]) == 0 || task["tab"] != "pending" {
				t.Fatal(endpoint, who, "no scoped results")
			}
			html := str(task, "html")
			if who == "Bob" {
				assertTaskOutput(t, html, "!Dune", "Aucune demande", "!tabCount")
				continue
			}
			row := obj(asList(result["requests"])[0])
			if row["menu"] != nil || row["steps"] != nil {
				t.Fatal("duplicate presentation on compact client")
			}
			assertTaskOutput(t, html, "Dune", `À valider<span class="tabCount">1</span>`, `aria-pressed="true"`, `data-task-date=`)
			if who == "Alice" {
				assertTaskOutput(t, html, `data-action="cancel"`, `!data-action="reject"`, `!data-action="choose"`, "!deleteRequest", `aria-current="step"`)
			} else {
				assertTaskOutput(t, html, `data-action="choose"`, `data-action="reject"`, "!requestSteps")
			}
			brief := call(t, a, who, endpoint+"?tasks=brief", nil, 200)
			if brief["taskPage"] != nil || obj(asList(brief["requests"])[0])["menu"] != nil {
				t.Fatal("compact refresh produced a page")
			}
		}
		queue := call(t, a, "Admin", endpoint+"?tasks=queue", nil, 200)
		assertTaskOutput(t, str(obj(queue["taskPage"]), "html"), "La file est vide", "!Dune", "!tabCount")
		if call(t, a, "Alice", endpoint+"?tasks=queue", nil, 200)["taskPage"] != nil {
			t.Fatal("reader requested administrative queue")
		}
	}
}

func TestTaskPageCounterAndLocalisation(t *testing.T) {
	rows := []M{sampleTask(1, "pending"), sampleTask(2, "pending"), sampleTask(3, "running")}
	p := panel{lang: "fr"}
	v := taskContext{admin: true}
	heading := func() string {
		p.Reset()
		p.taskHeading(v, "accepted", number(requestTotals(rows, true)["pending"]))
		return p.String()
	}
	assertTaskOutput(t, heading(), `À valider<span class="tabCount">2</span>`)
	rows[0]["status"] = "rejected"
	assertTaskOutput(t, heading(), `À valider<span class="tabCount">1</span>`)
	rows[1]["status"] = "rejected"
	assertTaskOutput(t, heading(), "!tabCount")
	for _, lang := range []string{"en", "es", "it", "pt"} {
		view := panel{lang: lang}
		view.taskHeading(v, "all", 3)
		view.pageNavigation("taskPage", "Demandes", 1, 4)
		if strings.Contains(view.String(), "Nouvelle demande") || strings.Count(view.String(), `data-action="taskPage"`) != 2 {
			t.Error(lang)
		}
	}
}
