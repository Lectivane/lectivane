package core

import (
	"strings"
	"testing"
)

func checkReading(t *testing.T, a *App, book, c M) {
	account := func(name string) any { return obj(call(t, a, name, "state", nil, 200)["user"])["id"] }
	alice, bob := account("Alice"), account("Bob")
	params := combine(book, M{"account": alice})
	other := combine(book, M{"account": bob})
	call(t, a, "", "reading/recent", nil, 401)
	call(t, a, "Bob", "reading/open", params, 403)
	call(t, a, "Alice", "reading/open", combine(params, M{"ref": "wrong"}), 404)
	call(t, a, "Alice", "reading/open", params, 200)
	pos := M{"loc": 52, "marks": []int{12, 52}, "quotes": []M{{"a": 14, "z": 16, "h": 2, "note": "privée"}}}
	save := combine(params, M{"position": pos, "progress": 23, "revision": 0, "settings": M{"prefs": M{"theme": 3, "foot": true}}})
	call(t, a, "Alice", "reading/save", combine(save, M{"progress": 105}), 400)
	call(t, a, "Alice", "reading/save", combine(save, M{"position": M{"loc": -1}}), 400)
	call(t, a, "Alice", "reading/save", combine(save, M{"settings": M{"prefs": M{"url": "bad"}}}), 400)
	result := call(t, a, "Alice", "reading/save", save, 200)
	call(t, a, "Alice", "reading/save", save, 409)
	saved := call(t, a, "Alice", "reading/open", params, 200)
	if number(saved["revision"]) == 0 || saved["revision"] != result["revision"] || number(obj(saved["position"])["loc"]) != 52 || !strings.Contains(encoded(saved), "privée") || !strings.Contains(encoded(saved), "theme") {
		t.Fatal(saved)
	}
	if s := call(t, a, "Bob", "reading/open", other, 200); number(s["revision"]) != 0 || strings.Contains(encoded(s), "privée") || strings.Contains(encoded(s), "theme") {
		t.Fatal(s)
	}
	if s := call(t, a, "Alice", "reading/recent", nil, 200); len(asList(s["items"])) != 1 || strings.Contains(encoded(s), "proof") || strings.Contains(encoded(s), "privée") {
		t.Fatal(s)
	}
	if s := call(t, a, "Bob", "reading/recent", nil, 200); len(asList(s["items"])) != 0 {
		t.Fatal(s)
	}
	call(t, a, "Admin", "services/grimmory", combine(c, M{"shareFiles": false}), 200)
	call(t, a, "Alice", "reading/open", params, 404)
	if s := call(t, a, "Alice", "reading/recent", nil, 200); len(asList(s["items"])) != 0 {
		t.Fatal(s)
	}
	call(t, a, "Admin", "services/grimmory", combine(c, M{"shareFiles": true}), 200)
	call(t, a, "Bob", "reading/remove", combine(params, result), 403)
	call(t, a, "Alice", "reading/remove", params, 409)
	call(t, a, "Alice", "reading/remove", combine(params, result), 200)
	if s := call(t, a, "Alice", "reading/recent", nil, 200); len(asList(s["items"])) != 0 {
		t.Fatal(s)
	}
}
