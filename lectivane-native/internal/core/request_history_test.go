package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteHistory(t *testing.T) {
	a := testApp(t)
	call(t, a, "Admin", "policies/2", M{"book": "request", "daily": "1"}, 200)
	input := M{"id": "dune", "format": "book"}
	call(t, a, "Alice", "requests", input, 200)
	request := func() M {
		t.Helper()
		list := asList(call(t, a, "Admin", "activity", nil, 200)["requests"])
		if len(list) != 1 {
			t.Fatalf("historique inattendu %v", len(list))
		}
		return obj(list[0])
	}
	path := "requests/1/delete"
	first := request()
	call(t, a, "", path, first, 401)
	call(t, a, "Bob", path, first, 403)
	call(t, a, "Alice", path, first, 403)
	call(t, a, "Admin", path, M{}, 409)
	call(t, a, "Admin", "requests/1/reject", M{"reason": "Autre édition"}, 200)
	call(t, a, "Admin", path, first, 409)
	rejected := request()
	if !yes(rejected["canDelete"]) {
		t.Fatal("suppression de la demande refusée indisponible")
	}
	call(t, a, "Bob", path, rejected, 403)
	call(t, a, "Alice", path, rejected, 200)
	call(t, a, "Admin", path, rejected, 404)
	if len(asList(call(t, a, "Admin", "activity", nil, 200)["requests"])) != 0 {
		t.Fatal("demande toujours affichée")
	}
	call(t, a, "Alice", "requests", input, 429)
	call(t, a, "Bob", "requests", input, 200)
	second := request()
	if number(second["id"]) != 2 {
		t.Fatal("identifiant réutilisé")
	}
	call(t, a, "Admin", "requests/2/delete", second, 200)
}

func TestDeletePreservesFilesAndLibrary(t *testing.T) {
	a := testApp(t)
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 200)
	call(t, a, "Admin", "requests/1/complete", M{}, 200)
	dest := filepath.Join(a.cfg.Downloads, "example.epub")
	if e := os.WriteFile(dest, []byte("original"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.exec(t.Context(), `UPDATE requests SET filename='example.epub' WHERE id=1;
 INSERT INTO imports(request_id,target,destination,status,error,updated,file_override) VALUES(1,'email','mail','running',NULL,0,NULL);
 INSERT INTO outputs VALUES(1,'example.epub');
 INSERT INTO autoselect VALUES(1,'selected','Test');
 INSERT INTO checksums VALUES(1,'x');
 INSERT INTO request_languages VALUES(1,'fr');
 INSERT INTO proposals VALUES(1,'Test','{}',9999999999999);`); e != nil {
		t.Fatal(e)
	}
	first := obj(asList(call(t, a, "Admin", "activity", nil, 200)["requests"])[0])
	if yes(first["canDelete"]) {
		t.Fatal("envoi en cours")
	}
	path := "requests/1/delete"
	call(t, a, "Admin", path, first, 409)
	if e := a.exec(t.Context(), "UPDATE imports SET status='mailed'"); e != nil {
		t.Fatal(e)
	}
	call(t, a, "Admin", path, first, 200)
	for _, table := range []string{"requests", "imports", "outputs", "autoselect", "checksums", "request_languages", "proposals"} {
		var count int
		if err := a.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatal(table, count, err)
		}
	}
	if buf, err := os.ReadFile(dest); err != nil || string(buf) != "original" {
		t.Fatal("fichier supprimé ou modifié")
	}
	state := call(t, a, "Alice", "state", nil, 200)
	if len(asList(state["library"])) != 1 || len(asList(state["requests"])) != 0 {
		t.Fatal("bibliothèque ou historique incohérent")
	}
	call(t, a, "Alice", "requests", M{"id": "dune", "format": "book"}, 409)
}

func TestDeleteWhileTransferring(t *testing.T) {
	a := App{Store: startDB(t)}
	for _, state := range []string{"queued", "running", "waiting"} {
		if e := a.exec(t.Context(), "INSERT INTO requests(id,user_id,book_id,format,status,created,updated) VALUES(1,2,'dune','book',?,1,1)", state); e != nil {
			t.Fatal(e)
		}
		if e := a.exec(t.Context(), "INSERT INTO autoselect VALUES(1,'searching',NULL)"); e != nil {
			t.Fatal(e)
		}
		err := a.removeRequest(t.Context(), user{ID: 1, Admin: 1}, 1, M{"status": state, "updated": 1})
		if f, ok := err.(fail); !ok || f.code != 409 {
			t.Fatalf("%s: %v", state, err)
		}
		if e := a.exec(t.Context(), "DELETE FROM autoselect; DELETE FROM requests"); e != nil {
			t.Fatal(e)
		}
	}
}
