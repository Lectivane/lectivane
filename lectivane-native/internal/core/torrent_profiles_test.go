package core

import (
	"archive/zip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTorrentProfiles(t *testing.T) {
	for _, tt := range []struct{ profile, preferred, secondary, check, excluded string }{
		{"book", "EPUB EPUB3 AZW3", "PDF MOBI FB2", "TXT ZIP", "MP3 CBZ CBR"},
		{"audio", "M4B MP3", "M4A FLAC OGG OPUS WAV", "ZIP Audiobook", "EPUB PDF CBZ CBR MP3.EPUB"},
		{"manga", "EPUB3 CBZ CBR", "PDF", "EPUB ZIP", "M4B MOBI TXT FB2 AZW3"},
		{"bd", "EPUB3 CBZ CBR", "PDF", "EPUB ZIP", "MP3 MOBI TXT"},
	} {
		t.Run(tt.profile, func(t *testing.T) {
			b := M{"title": "Le voyage", "author": "Léa Dumas", "genre": map[string]string{"bd": "Bande dessinée", "manga": "Manga"}[tt.profile]}
			f := "book"
			if tt.profile == "audio" {
				f = "audio"
			}
			bestSecondary, worstPreferred := 0, 10000
			for tier, formats := range []string{tt.excluded, tt.check, tt.secondary, tt.preferred} {
				for ext := range strings.FieldsSeq(formats) {
					row := releaseFixture("Le voyage Léa Dumas FR " + ext)
					if tier == 3 {
						row["seeds"] = 1
					} else {
						row["seeds"] = 500
					}
					if f == "audio" {
						row["categories"] = []string{"3030"}
					} else {
						row["categories"] = []string{"7000"}
					}
					c, reason := manualCandidate(b, row, f, "", "fr", true)
					auto, ok := assess(b, row, f, "", "fr")
					if tier == 0 {
						if reason == "" || ok {
							t.Errorf("%s accepté %s", ext, reason)
						}
						continue
					}
					if reason != "" || yes(c.row["distant"]) || str(c.row, "formatHint") == "" || str(c.row, "mediaProfile") != tt.profile {
						t.Errorf("%s %q %+v", ext, reason, c)
					}
					if tier == 1 {
						if c.strict || !yes(c.row["review"]) || !yes(c.row["otherFormat"]) || ok && auto.strict {
							t.Errorf("validation manuelle absente : %s", ext)
						}
					} else if !ok || !auto.strict || !c.strict || yes(c.row["otherFormat"]) {
						t.Errorf("format reconnu déclassé : %s", ext)
					}
					if tier == 2 {
						bestSecondary = max(bestSecondary, auto.score)
					}
					if tier == 3 {
						worstPreferred = min(worstPreferred, auto.score)
					}
				}
			}
			if worstPreferred <= bestSecondary {
				t.Errorf("priorité du profil perdue %d <= %d", worstPreferred, bestSecondary)
			}
		})
	}
}

func TestTorrentProfileEPUB3(t *testing.T) {
	for _, kind := range []string{"manga", "bd"} {
		book := searchReference(M{"title": "Le voyage", "author": "Léa Dumas"}, M{"category": kind, "format": "book"})
		cbz, ok := assess(book, combine(releaseFixture("Le voyage Léa Dumas FR CBZ"), M{"seeds": 500}), "book", "", "fr")
		if !ok || !cbz.strict {
			t.Fatal("CBZ de référence")
		}
		for _, label := range []string{"EPUB3", "ePub 3", "EPUB v3", "ePub 3.0", "EPUB3.epub"} {
			row := combine(releaseFixture("Le voyage Léa Dumas FR "+label), M{"seeds": 1})
			got, why := manualCandidate(book, row, "book", "", "fr", false)
			if why != "" || !got.strict || !yes(got.row["epub3"]) || got.row["ext"] != "epub" || got.score <= cbz.score {
				t.Errorf("%s %s %s : %+v", kind, label, why, got)
			}
		}
		for _, label := range []string{"EPUB", "EPUB2", "T03 EPUB", "EPUB3 PDF", "EPUB3 MP3", "EPUB3 T04", "EPUB3 pack", "EPUB2 EPUB3"} {
			c, ok := assess(book, releaseFixture("Le voyage Léa Dumas FR "+label), "book", "", "fr")
			if ok && c.strict {
				t.Errorf("%s automatique", label)
			}
		}
	}
}

func TestTorrentProfileBoundaries(t *testing.T) {
	for _, tt := range []struct {
		f, label string
		size     int
	}{
		{"audio", "MP3 M4B", 240000000}, {"book", "EPUB PDF", 2500000}, {"audio", "MP3", 1024},
		{"book", "EPUB", 800 << 20}, {"audio", "", 0}, {"audio", "ZIP MP3", 700 << 20},
	} {
		b := M{"title": "Eragon", "author": "Christopher Paolini"}
		r := releaseFixture("Eragon Christopher Paolini FR " + tt.label)
		r["size"] = tt.size
		if tt.f == "audio" {
			r["categories"] = []string{"3030"}
		}
		c, why := manualCandidate(b, r, tt.f, "", "fr", false)
		if why != "" || !yes(c.row["otherFormat"]) || c.strict {
			t.Errorf("%s : %s %+v", tt.label, why, c)
		}
		if x, ok := assess(b, r, tt.f, "", "fr"); ok && x.strict {
			t.Errorf("automatique : %s", tt.label)
		}
	}
}

func TestTorrentProfileCards(t *testing.T) {
	a := testApp(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/v1/search" {
			t.Error("appel inattendu")
			w.WriteHeader(403)
			return
		}
		fmt.Fprint(w, `[
 {"protocol":"torrent","title":"Le voyage Léa Dumas FR EPUB","downloadUrl":"https://test.invalid/epub","seeders":500},
 {"protocol":"torrent","title":"Le voyage Léa Dumas FR EPUB3","downloadUrl":"https://test.invalid/epub3","seeders":1},
 {"protocol":"torrent","title":"Le voyage Léa Dumas FR PDF","downloadUrl":"https://test.invalid/pdf","seeders":500},
 {"protocol":"torrent","title":"Le voyage Léa Dumas FR CBZ","downloadUrl":"https://test.invalid/cbz","seeders":1},
 {"protocol":"torrent","title":"Le voyage Léa Dumas FR MOBI","downloadUrl":"https://test.invalid/mobi","seeders":500},
 {"protocol":"torrent","title":"Le voyage Léa Dumas EN EPUB","downloadUrl":"https://test.invalid/en","seeders":500}
 ]`)
	}))
	defer server.Close()
	call(t, a, "Admin", "services/prowlarr", M{"url": server.URL, "enabled": true, "key": "index"}, 200)
	b := M{"id": "profile-manga", "title": "Le voyage", "author": "Léa Dumas", "genre": "Manga", "formats": []string{"book"}, "language": "Français", "preferred": "book"}
	if err := a.saveBooks(t.Context(), []M{b}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alice", "Admin"} {
		call(t, a, name, "discovery/preferences", M{"language": "fr"}, 200)
		result := call(t, a, name, "suggestions", M{"id": b["id"], "format": "book", "view": "cards"}, 200)
		rows, others := asList(result["rows"]), asList(result["otherFormats"])
		if len(rows) != 3 || obj(rows[0])["type"] != "EPUB 3" || obj(rows[1])["ext"] != "cbz" || len(others) != 1 || strings.Contains(encoded(result), "test.invalid") {
			t.Fatalf("%s : %d résultats, %d autres formats", name, len(rows), len(others))
		}
		o := obj(others[0])
		if !yes(o["otherFormat"]) || !yes(o["requireAck"]) || yes(o["strongMatch"]) || o["ext"] != "epub" || name == "Alice" && yes(o["direct"]) {
			t.Fatal(name, o["match"])
		}
		call(t, a, name, "select", M{"ticket": o["ticket"]}, 403)
	}
}

func TestTorrentProfilePayload(t *testing.T) {
	for _, tt := range []struct {
		profile, title, ext string
		automatic, allow    bool
	}{
		{"manga", "EPUB3", "epub", true, true}, {"manga", "EPUB", "epub", true, false},
		{"bd", "EPUB", "epub", false, true}, {"manga", "CBZ", "epub", false, false},
		{"bd", "CBR", "mobi", false, false}, {"book", "PDF", "cbz", true, false},
		{"book", "EPUB PDF", "pdf", false, true}, {"book", "ZIP", "pdf", false, true},
		{"audio", "M4B", "mp3", true, false}, {"audio", "MP3", "mp3", true, true},
		{"audio", "MP3", "epub", false, false}, {"audio", "ZIP", "mp3", false, true},
		{"manga", "EPUB3", "zip", true, false}, {"book", "TXT", "txt", true, false},
	} {
		f := "book"
		if tt.profile == "audio" {
			f = "audio"
		}
		r := M{"format": f, "category": tt.profile, "source": "torrent", "options": encoded(M{"releaseTitle": "Eragon FR " + tt.title, "automatic": tt.automatic})}
		if (checkTorrentPayload(r, tt.ext) == nil) != tt.allow {
			t.Errorf("%+v", tt)
		}
	}
}

func TestTorrentProfileQueue(t *testing.T) {
	for _, scenario := range []string{"epub3", "review"} {
		t.Run(scenario, func(t *testing.T) {
			a := testApp(t)
			ctx := t.Context()
			call(t, a, "Admin", "scheduler", M{"paused": true, "parallel": 1}, 200)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != "/api/v1/search" {
					t.Error("transfert inattendu")
					w.WriteHeader(403)
					return
				}
				names := []string{"EPUB", "ZIP", "T04 EPUB3", "MP3", "CBZ EPUB3", "Intégrale CBZ", "MOBI", "T01-05 CBZ"}
				if scenario == "epub3" {
					names = append(names, "CBZ", "PDF", "EPUB 3")
				}
				var rows []M
				for i, label := range names {
					rows = append(rows, M{"protocol": "torrent", "title": "Le voyage Léa Dumas FR " + label, "downloadUrl": fmt.Sprintf("https://test.invalid/%d", i), "seeders": 500 / (i + 1), "size": 8 << 20})
				}
				fmt.Fprint(w, encoded(rows))
			}))
			defer srv.Close()
			call(t, a, "Admin", "services/prowlarr", M{"url": srv.URL, "enabled": true, "key": "index"}, 200)
			call(t, a, "Admin", "services/torrent", M{"enabled": true, "url": srv.URL, "auth": "none"}, 200)
			call(t, a, "Admin", "policies/2", M{"book": "auto", "manga": "auto", "audio": "deny"}, 200)
			b := shape(M{"id": "test:automatic-manga", "title": "Le voyage", "author": "Léa Dumas", "genre": "Manga", "formats": []string{"book"}, "language": "fr"})
			if e := a.saveBooks(ctx, []M{b}); e != nil {
				t.Fatal(e)
			}
			call(t, a, "Alice", "requests", M{"id": b["id"], "format": "book", "category": "manga"}, 200)
			r, e := a.requestRow(ctx, 1)
			if e != nil || r["status"] != "waiting" {
				t.Fatal(e, r["status"])
			}
			a.autoSelect(ctx, r)
			row, e := a.requestRow(ctx, 1)
			if e != nil {
				t.Fatal(e)
			}
			if scenario == "review" {
				if row["status"] != "waiting" || row["phase"] != "review" {
					t.Fatal("attente attendue", row["status"], row["phase"])
				}
			} else if row["status"] != "queued" || !strings.HasSuffix(str(decode(row["options"]), "releaseTitle"), "EPUB 3") {
				t.Fatal("choix EPUB 3 attendu", row["status"], row["phase"])
			}
		})
	}
}

func TestTorrentProfileEditions(t *testing.T) {
	b := M{"title": "Le voyage", "author": "Léa Dumas", "genre": "Manga"}
	for _, extra := range []string{"T01-05 CBZ", "Tome 1 à 3 PDF", "Tomes 01–06 EPUB3", "T02.T05 CBR", "Intégrale CBZ"} {
		if c, why := manualCandidate(b, releaseFixture("Le voyage Léa Dumas FR "+extra), "book", "", "fr", true); why == "" {
			t.Errorf("lot admis %s : %+v", extra, c.row)
		}
	}
	for _, label := range []string{"Le voyage Léa Dumas FR EPUB3 MP3", "Le voyage Léa Dumas FR EPUB3 EXE", "Le voyage Léa Dumas FR 7z"} {
		if _, why := manualCandidate(b, releaseFixture(label), "book", "", "fr", true); why == "" {
			t.Errorf("mélange admis %s", label)
		}
	}
}

func TestTorrentProfileReadEPUB(t *testing.T) {
	for _, v := range []string{"3.0", "2.0", "", "30"} {
		dir := t.TempDir()
		file, err := os.Create(filepath.Join(dir, "book.epub"))
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(file)
		for _, entry := range [][2]string{
			{"mimetype", "application/epub+zip"},
			{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="OPS/package.opf"/></rootfiles></container>`},
			{"OPS/package.opf", `<package version="` + v + `"><metadata/><manifest><item id="p"/></manifest></package>`},
		} {
			w, e := z.Create(entry[0])
			if e != nil {
				t.Fatal(e)
			}
			if _, e = fmt.Fprint(w, entry[1]); e != nil {
				t.Fatal(e)
			}
		}
		if z.Close() != nil || file.Close() != nil {
			t.Fatal("écriture EPUB")
		}
		r := M{"format": "book", "category": "manga", "source": "torrent", "options": encoded(M{"releaseTitle": "Eragon FR EPUB3", "automatic": true})}
		f, e := os.Open(file.Name())
		if e != nil {
			t.Fatal(e)
		}
		err = checkTorrentFile(r, f)
		_ = f.Close()
		if (err == nil) != (v == "3.0") {
			t.Errorf("EPUB %q: %v", v, err)
		}
	}
}
