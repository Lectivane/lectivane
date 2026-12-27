package core

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func linkMessage(t *testing.T, messages <-chan string) string {
	t.Helper()
	select {
	case msg := <-messages:
		// Unfold quoted-printable URLs in the plain text and HTML parts.
		body := strings.NewReplacer("=\r\n", "", "=3D", "=").Replace(msg)
		links := regexp.MustCompile(`https://lecture\.example\.org/#retrait=([a-f0-9]{64})`).FindAllStringSubmatch(body, -1)
		if len(links) != 2 || links[0][1] != links[1][1] || !strings.Contains(body, "48 h") || !strings.Contains(msg, "To: reader@example.org") || strings.Contains(msg, "Content-Disposition: attachment") || strings.Contains(body, "est en pièce jointe") {
			t.Fatalf("lien absent du texte ou du HTML, ou pièce jointe inattendue (%d liens)", len(links))
		}
		return "mail-link/" + links[0][1]
	case <-time.After(4 * time.Second):
		t.Fatal("mail de test manquant")
	}
	return ""
}

func checkLinkedFile(t *testing.T, a *App, path, content string) {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/"+path+"?file=1", nil)
	r.Header.Set("X-Lectivane-Proxy", a.cfg.Proxy)
	r.Header.Set("X-Lectivane-User", "Alice")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != content || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("téléchargement incorrect %d (%d octets)", w.Code, w.Body.Len())
	}
}

func TestLargeMailForRequest(t *testing.T) {
	a := testApp(t)
	ctx := t.Context()
	cfg, sent, messages := mailSinkWithLines(t, true)
	cfg["test"], cfg["maxMB"] = false, 1
	for _, base := range []string{"http://lecture.example.org", "https://name@lecture.example.org", "https://lecture.example.org/file", "https://lecture.example.org?x=1", "https://lecture.example.org#test", "https://lecture.example.org:70000"} {
		if _, err := mailLinkBase(base); err == nil {
			t.Errorf("adresse acceptée %s", base)
		}
	}
	call(t, a, "Admin", "smtp", cfg, 200)
	call(t, a, "Admin", "recipients/2", M{"address": "reader@example.org", "device": "alice@kindle.com"}, 200)
	content := "%PDF-1.6 test" + strings.Repeat("x", 1<<20)
	if err := os.WriteFile(filepath.Join(a.cfg.Downloads, "sample.pdf"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, `INSERT INTO requests(id,user_id,book_id,format,status,created,updated,filename,bytes) VALUES(103,2,'dune','book','done',1,1,'sample.pdf',?)`, len(content)); err != nil {
		t.Fatal(err)
	}
	if err := a.exec(ctx, "INSERT INTO checksums VALUES(103,?)", digest(content)); err != nil {
		t.Fatal(err)
	}
	addr := M{"id": 103, "address": "reader@example.org"}
	status := func(want string) {
		t.Helper()
		waitFor(t, func() bool {
			row, _ := a.one(ctx, "SELECT status,error FROM imports WHERE request_id=103 AND target='email'")
			if row["status"] == "failed" {
				t.Fatal(row)
			}
			return row["status"] == want && row["error"] == nil
		})
	}
	call(t, a, "Alice", "mail", addr, 200)
	status("oversize")
	cfg["linkBase"] = "https://lecture.example.org/"
	call(t, a, "Admin", "smtp", cfg, 200)
	call(t, a, "Alice", "mail", M{"id": 103, "address": "alice@kindle.com"}, 200)
	status("oversize")
	if sent.Load() != 0 {
		t.Fatal("envoi non sollicité ou vers une liseuse")
	}
	call(t, a, "Alice", "mail", addr, 200)
	status("linked")
	path := linkMessage(t, messages)
	call(t, a, "", path, nil, 401)
	call(t, a, "Bob", path+"?file=1", nil, 404)
	call(t, a, "Admin", path, nil, 404)
	call(t, a, "Alice", path+"0", nil, 404)
	res := call(t, a, "Alice", path, nil, 200)
	if str(res, "title") == "" || number(res["expires"]) < now()+(47*time.Hour).Milliseconds() || number(res["expires"]) > now()+mailLinkLifetime.Milliseconds() {
		t.Fatal(res)
	}
	checkLinkedFile(t, a, path, content)
	call(t, a, "Alice", "mail", addr, 409)
	call(t, a, "Alice", "mail", combine(addr, M{"resend": true}), 200)
	status("linked")
	second := linkMessage(t, messages)
	if second == path {
		t.Fatal("jeton réutilisé")
	}
	if err := a.exec(ctx, "UPDATE mail_links SET expires=1 WHERE token_hash=?", digest(strings.TrimPrefix(path, "mail-link/"))); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", path+"?file=1", nil, 404)
	call(t, a, "Alice", second, nil, 200)
	call(t, a, "Admin", "recipients/2", M{"address": "other@example.org"}, 200)
	call(t, a, "Alice", second+"?file=1", nil, 404)
	call(t, a, "Admin", "recipients/2", M{"address": "reader@example.org"}, 200)
	if err := a.exec(ctx, "UPDATE checksums SET digest='changed' WHERE request_id=103"); err != nil {
		t.Fatal(err)
	}
	call(t, a, "Alice", second, nil, 404)
}

func TestLargeMailLibraryFiles(t *testing.T) {
	a := testApp(t)
	cfg, _, messages := mailSinkWithLines(t, true)
	cfg["test"], cfg["maxMB"], cfg["linkBase"] = false, 1, "https://lecture.example.org"
	call(t, a, "Admin", "smtp", cfg, 200)
	call(t, a, "Admin", "recipients/2", M{"address": "reader@example.org"}, 200)
	content := "%PDF-1.6 test" + strings.Repeat("A", 1<<20)
	var gets atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/copy.pdf" {
			gets.Add(1)
			w.Header().Set("Content-Type", "application/pdf")
			w.(http.Flusher).Flush()
			io.WriteString(w, content)
			return
		}
		fmt.Fprintf(w, `<feed><entry><id>urn:book:19</id><title>Le phare</title><author><name>Test</name></author>
  <link rel="http://opds-spec.org/acquisition" href="/copy.pdf" type="application/pdf" length="%d"/></entry></feed>`, len(content))
	}))
	defer srv.Close()
	call(t, a, "Admin", "services/grimmory", M{"enabled": true, "url": srv.URL, "username": "u", "password": "p", "shareFiles": true}, 200)
	call(t, a, "Admin", "sync/grimmory", M{}, 200)
	id := "grimmory:" + digest("urn:book:19")
	files := asList(call(t, a, "Alice", "library/files?origin=grimmory&format=book&id="+url.QueryEscape(id), nil, 200)["files"])
	if len(files) != 1 {
		t.Fatal(files)
	}
	mail := M{"format": "book", "origin": "grimmory", "id": id, "ref": obj(files[0])["ref"], "mailAddress": "reader@example.org"}
	if !yes(call(t, a, "Alice", "library/mail", mail, 200)["linked"]) || gets.Load() != 0 {
		t.Fatal("inutile de charger un fichier dont la taille est connue")
	}
	path := linkMessage(t, messages)
	call(t, a, "Alice", path, nil, 200)
	checkLinkedFile(t, a, path, content)
	if err := a.exec(t.Context(), "UPDATE library_files SET bytes=0 WHERE book_id=?", id); err != nil {
		t.Fatal(err)
	}
	if !yes(call(t, a, "Alice", "library/mail", mail, 200)["linked"]) {
		t.Fatal("taille inconnue")
	}
	second := linkMessage(t, messages)
	call(t, a, "Admin", "policies/2", M{"book": "deny", "audio": "request"}, 200)
	call(t, a, "Alice", path, nil, 404)
	call(t, a, "Alice", second+"?file=1", nil, 404)
}
