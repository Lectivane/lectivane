package core

import (
	"archive/zip"
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func TestOIDCCallback(t *testing.T) {
	a := testApp(t)
	// The issuer signs ephemeral tokens for this test only.
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	signer, e := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key}, (&jose.SignerOptions{}).WithHeader("kid", "test"))
	if e != nil {
		t.Fatal(e)
	}
	var challenge, nonce atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(M{"issuer": issuer, "authorization_endpoint": issuer + "/auth", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"ES256"}, "code_challenge_methods_supported": []string{"S256"}})
		case "/keys":
			_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, KeyID: "test", Algorithm: "ES256", Use: "sig"}}})
		case "/token":
			sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
			if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge.Load() || r.FormValue("code") != "valid" {
				w.WriteHeader(400)
				return
			}
			token, err := jwt.Signed(signer).Claims(M{"iss": issuer, "sub": "42", "aud": "lectivane", "exp": time.Now().Unix() + 120, "iat": time.Now().Unix(), "nonce": nonce.Load(), "preferred_username": "Alice", "groups": []string{"readers"}}).Serialize()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			_ = json.NewEncoder(w).Encode(M{"access_token": "fake", "token_type": "Bearer", "id_token": token})
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c := M{"enabled": true, "base": "http://localhost:8792", "issuer": server.URL, "clientId": "lectivane", "method": "none", "autoCreate": true, "requiredGroup": "readers", "adminGroup": "operators"}
	call(t, a, "Admin", "oidc", c, 200)
	start := httptest.NewRecorder()
	res, e := a.startOIDC(start, httptest.NewRequest("POST", "/api/oidc/start", nil), user{}, M{})
	if e != nil {
		t.Fatal(e)
	}
	endpoint, e := url.Parse(str(obj(res), "url"))
	if e != nil {
		t.Fatal(e)
	}
	params := endpoint.Query()
	nonce.Store(params.Get("nonce"))
	challenge.Store(params.Get("code_challenge"))
	if params.Get("code_challenge_method") != "S256" || params.Get("nonce") == "" {
		t.Fatal("PKCE ou nonce absent")
	}
	r := httptest.NewRequest("GET", "/api/oidc/callback?code=valid&state="+params.Get("state"), nil)
	flow := start.Result().Cookies()[0]
	r.AddCookie(flow)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code != 303 || w.Header().Get("Location") != "/?oidc=signedin" {
		t.Fatalf("callback %d %v", w.Code, w.Header().Get("Location"))
	}
	login := httptest.NewRequest("GET", "/api/state", nil)
	for _, v := range w.Result().Cookies() {
		if v.Name == cookie {
			login.AddCookie(v)
		}
	}
	u, e := a.identity(login)
	if e != nil || u.OIDC != 1 || u.ID <= 3 || u.Admin != 0 || u.Name == "Alice" {
		t.Fatal("fusion de comptes ou droits incorrects", e)
	}
	if a.loginOIDC(httptest.NewRecorder(), r, user{}) == "signedin" {
		t.Fatal("état rejoué")
	}
	c["enabled"] = false
	call(t, a, "Admin", "oidc", c, 200)
	if usr, _ := a.identity(login); usr.ID != 0 {
		t.Fatal("session OIDC non révoquée")
	}
}
func mailSink(t *testing.T) (M, *atomic.Int32, <-chan string) {
	return mailSinkWithLines(t, false)
}

func mailSinkWithLines(t *testing.T, keepLines bool) (M, *atomic.Int32, <-chan string) {
	t.Helper()
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = l.Close() })
	var sent atomic.Int32
	messages := make(chan string, 1)
	go func() {
		for range 2 {
			conn, e := l.Accept()
			if e != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			fmt.Fprint(conn, "220 localhost ESMTP\r\n")
			scan := bufio.NewScanner(conn)
			receiving := false
			var buf strings.Builder
			for scan.Scan() {
				line := scan.Text()
				if receiving {
					if line == "." {
						receiving = false
						messages <- buf.String()
						fmt.Fprint(conn, "250 queued\r\n")
					} else {
						buf.WriteString(line)
						if keepLines {
							buf.WriteString("\r\n")
						}
					}
					continue
				}
				if line == "QUIT" {
					fmt.Fprint(conn, "221 bye\r\n")
					break
				}
				if line == "DATA" {
					sent.Add(1)
					receiving = true
					fmt.Fprint(conn, "354 start\r\n")
					continue
				}
				fmt.Fprint(conn, "250 localhost\r\n")
			}
			_ = conn.Close()
		}
	}()
	c := M{"host": "127.0.0.1", "port": l.Addr().(*net.TCPAddr).Port, "test": true, "enabled": true, "security": "relay", "from": "test@example.com", "formats": []string{"book"}}
	return c, &sent, messages
}

func TestSMTPCheckAndMessage(t *testing.T) {
	a := testApp(t)
	c, sent, messages := mailSink(t)
	call(t, a, "Admin", "smtp", c, 200)
	if sent.Load() != 0 {
		t.Fatal("message envoyé lors du test")
	}
	c["test"] = false
	call(t, a, "Admin", "smtp", c, 200)
	file, e := os.CreateTemp(t.TempDir(), "mail-*.pdf")
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	_, _ = io.WriteString(file, "test")
	_, _ = file.Seek(0, 0)
	content, e := renderMail(nil, mailBook{Reader: "Alice", Title: "Titre", Ext: "pdf", Size: 4})
	if e != nil {
		t.Fatal(e)
	}
	if e = smtpDelivery(t.Context(), a.config("smtp"), "reader@example.com", file, "essai.pdf", content); e != nil {
		t.Fatal(e)
	}
	if m := <-messages; !strings.Contains(m, "dGVzdA==") || !strings.Contains(m, "essai.pdf") {
		t.Fatal("pièce jointe manquante")
	}
	c["host"] = "someone@example.com"
	call(t, a, "Admin", "smtp", c, 400)
}
func TestCalibreWebUpload(t *testing.T) {
	a := testApp(t)
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			if r.Method == "GET" {
				fmt.Fprint(w, `<input value="token1" name="csrf_token">`)
				return
			}
			if r.FormValue("csrf_token") != "token1" || r.FormValue("password") != "fake" {
				w.WriteHeader(401)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "test", Path: "/"})
			http.Redirect(w, r, "/", http.StatusFound)
		case "/":
			if _, e := r.Cookie("session"); e != nil {
				w.WriteHeader(401)
				return
			}
			fmt.Fprint(w, `<form id="form-upload"><input name="csrf_token" value="token2"><input name="btn-upload"></form>`)
		case "/upload":
			f, _, e := r.FormFile("btn-upload")
			if e != nil {
				w.WriteHeader(400)
				return
			}
			_ = f.Close()
			if r.FormValue("csrf_token") != "token2" {
				w.WriteHeader(403)
				return
			}
			n.Add(1)
			fmt.Fprint(w, `{"location":"/book/20"}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := M{"url": srv.URL, "username": "u", "password": "fake"}
	file, e := os.CreateTemp(t.TempDir(), "file-*")
	if e != nil {
		t.Fatal(e)
	}
	defer file.Close()
	if ref, err := a.upload(t.Context(), "calibre", c, file, "book.epub"); err != nil || n.Load() != 1 || ref != "20" {
		t.Fatal("Calibre-Web upload ID", ref, err)
	}
}
func TestArchiveValidation(t *testing.T) {
	for _, item := range []string{"../book.pdf", "book.pdf"} {
		file, e := os.CreateTemp(t.TempDir(), "books-*.zip")
		if e != nil {
			t.Fatal(e)
		}
		w := zip.NewWriter(file)
		part, e := w.Create(item)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = io.WriteString(part, "%PDF-1.6 test")
		if e = w.Close(); e != nil {
			t.Fatal(e)
		}
		out, e := extract(t.Context(), file, "book", t.TempDir())
		_ = file.Close()
		if item == "book.pdf" {
			if e != nil {
				t.Fatal(e)
			}
			_ = out.Close()
		} else if e == nil {
			t.Fatal("chemin hors de l’archive accepté")
		}
	}
}
func TestEditionLanguages(t *testing.T) {
	b := M{"language": "Français", "formats": []string{"book", "audio"}, "audioEdition": M{"language": "English"}}
	if inLanguage(b, "pt") != nil || inLanguage(b, "fr")["preferred"] != "book" || inLanguage(b, "en")["preferred"] != "audio" {
		t.Fatal("langue de l’édition ignorée")
	}
	if code("pt-BR") != "pt" || code("fr,en") != "" {
		t.Fatal("langue non reconnue")
	}
}
