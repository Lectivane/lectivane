package assistant

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelBoundary(t *testing.T) {
	for _, tc := range []struct {
		reply string
		fails bool
		count int
	}{
		{`{"items":[{"index":0,"author":"Isaac Asimov","jacket":0,"year":"1990","confidence":95,"reason":"Graphie de l’auteur","record":"another","approve":true,"url":"https://bad"}]}`, false, 1},
		{`{"items":[{"index":0,"jacket":12,"year":"1800","coverRef":"bad"}]}`, false, 0},
		{`{"items":[]}`, false, 0},
		{`{"items":[{"index":2,"title":"autre"}]}`, true, 0},
		{`{"items":[{"index":0,"author":"a"},{"index":0,"author":"b"}]}`, true, 0},
		{`{"items":[{"index":0.5}]}`, true, 0},
		{"invalid", true, 0},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			b, _ := io.ReadAll(q.Body)
			if q.Header.Get("Authorization") != "Bearer model-key" || q.Method != "POST" {
				t.Error("model auth")
			}
			for _, secret := range []string{"private-record", "private-jacket", "private-lease", "private-token", "private-other", "coverRef"} {
				if strings.Contains(string(b), secret) {
					t.Error("unexpected identifier", secret)
				}
			}
			if !strings.Contains(string(b), "Issac Asimov") {
				t.Error("book missing")
			}
			_ = json.NewEncoder(w).Encode(object{"choices": []object{{"message": object{"content": tc.reply}}}})
		}))
		r := relay{client: s.Client(), endpoint: s.URL, model: "test", key: "model-key", token: "private-token"}
		in := object{"scope": "selection", "lease": "private-lease", "unused": "private-other", "items": []any{object{
			"record": "private-record", "author": "Issac Asimov", "editions": []any{object{"coverRef": "private-jacket", "year": "1990"}},
		}}}
		out, err := r.suggest(context.Background(), in)
		s.Close()
		if (err != nil) != tc.fails || len(out) != tc.count {
			t.Fatalf("reply %s, err %v, out %#v", tc.reply, err, out)
		}
		if len(out) == 1 {
			p := out[0]
			if len(p) != 6 || p["author"] != "Isaac Asimov" || p["record"] != "private-record" || p["coverRef"] != "private-jacket" || p["year"] != "1990" {
				t.Fatal(p)
			}
		}
	}
}

func TestRelayTargets(t *testing.T) {
	for u, accept := range map[string]bool{
		"http://127.0.0.1:11434/v1/chat/completions": true, "http://[::1]:8792/mcp": true,
		"https://example.org/v1/chat/completions": true, "http://example.org": false,
		"http://127.0.0.1.evil.example": false, "https://secret@example.org": false,
		"https://example.org?token=x": false, "file:///tmp/cache": false,
	} {
		if validURL(u) != accept {
			t.Errorf("url %s", u)
		}
	}
}
