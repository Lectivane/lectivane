package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profileEPUB(t *testing.T, subjects []string, fixed, rtl bool) M {
	t.Helper()
	var tags, direction, page string
	for _, s := range subjects {
		tags += "<dc:subject>" + s + "</dc:subject>"
	}
	if rtl {
		direction = ` page-progression-direction="rtl"`
	}
	page = "<html><body>Un roman.</body></html>"
	if fixed {
		tags += `<meta property="rendition:layout">pre-paginated</meta>`
		page = `<html><body><svg><image href="p.jpg"/></svg></body></html>`
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "essai.epub"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	files := map[string]string{
		"mimetype":               "application/epub+zip",
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="package.opf"/></rootfiles></container>`,
	}
	var manifest, spine string
	for _, id := range []string{"p", "q", "r", "s"} {
		files[id+".xhtml"] = page
		manifest += `<item id="` + id + `" href="` + id + `.xhtml" media-type="application/xhtml+xml"/>`
		spine += `<itemref idref="` + id + `"/>`
	}
	files["package.opf"] = `<package version="3.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Les îles</dc:title><dc:creator>Camille</dc:creator>` + tags + `</metadata><manifest>` + manifest + `</manifest><spine` + direction + `>` + spine + `</spine></package>`
	for name, data := range files {
		item, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = item.Write([]byte(data)); e != nil {
			t.Fatal(e)
		}
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	stat, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := depositFile(f, "essai.epub", "epub", stat.Size())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestProfileAcrossViews(t *testing.T) {
	for _, tc := range []struct {
		subjects, want string
		fixed, rtl     bool
	}{
		{"Manga|Aventure", "manga", true, true}, {"Aventure|Manga", "manga", true, true},
		{"Bandes dessinées|Aventure", "bd", false, false}, {"Roman graphique", "bd", false, false},
		{"BD et mangas", "book", false, false}, {"Roman", "book", true, true}, {"", "book", true, true},
		{"Comics|Manga", "manga", false, false}, {"Shōnen", "manga", false, false},
	} {
		b := profileEPUB(t, strings.FieldsFunc(tc.subjects, func(r rune) bool { return r == '|' }), tc.fixed, tc.rtl)
		b["id"] = "essai"
		b["formats"] = []string{"book", "audio"}
		if got := depositKind(b, "epub", depositKinds("epub", M{})); got != tc.want {
			t.Errorf("%q dépôt %q, want %q", tc.subjects, got, tc.want)
		}
		got, _ := classify(b, M{"ext": "epub"}, M{"enabled": true}, M{}, "", "")
		if got != tc.want || torrentProfile(b, M{"title": "Les îles EPUB3"}, "book") != tc.want || dailyCandidate(b, "any").printKind != tc.want {
			t.Errorf("%q désaccord %s / %s / %s", tc.subjects, got, torrentProfile(b, nil, "book"), dailyCandidate(b, "any").printKind)
		}
		if torrentProfile(b, nil, "audio") != "audio" {
			t.Error("audio")
		}
	}
}

func TestProfileThumbnails(t *testing.T) {
	b := M{"title": "Les îles", "genre": "Aventure", "opdsCover": "private", "readerId": "private"}
	if c := volumeCover(b, "book", "Manga"); c["mediaKind"] != "manga" || c["opdsCover"] != nil || c["readerId"] != nil || b["archiveMatch"] != nil {
		t.Fatal("projection de la miniature", c)
	}
	if volumeCover(b, "audio", "Manga")["mediaKind"] != "audio" || activityCover(b, "book")["mediaKind"] != "book" {
		t.Fatal("édition ou catégorie par défaut incorrecte")
	}
	b["genre"] = "Bande dessinée"
	if volumeCover(b, "book", "Manga")["mediaKind"] != "bd" || activityCover(b, "book")["mediaKind"] != "bd" {
		t.Fatal("le profil du tome doit rester prioritaire")
	}
}

func TestProfileTitleAndDefault(t *testing.T) {
	guide := M{"title": "Le guide du manga"}
	if excludesComic(guide, M{"title": "Le.guide.du.manga.FR.EPUB3"}, "book") || !excludesComic(guide, M{"title": "Le.guide.du.manga.FR.CBZ"}, "book") {
		t.Fatal("le titre répété masque le type de fichier")
	}
	for _, tc := range []struct{ title, genre, want string }{
		{"Le guide du manga", "Essai", "book"}, {"Histoire de la BD", "", "book"}, {"Le dessin manga pas à pas", "Roman", "book"},
		{"Les îles [Manga]", "", "manga"}, {"Les îles (BD)", "", "bd"}, {"Les îles", "BD et mangas", "book"},
	} {
		b := M{"title": tc.title, "genre": tc.genre}
		k, _ := classify(b, M{"releaseTitle": tc.title + " FR EPUB3"}, M{"enabled": true}, M{}, "", "")
		if got := torrentProfile(b, nil, "book"); got != tc.want || k != tc.want || depositKind(b, "epub", depositKinds("epub", M{})) != tc.want {
			t.Errorf("%q: torrent=%q classification=%q", tc.title, got, k)
		}
	}
}

func TestProfileLayoutSignals(t *testing.T) {
	kinds := depositKinds("epub", M{})
	for _, tc := range []struct {
		subject    string
		fixed, rtl bool
		want       string
	}{
		{"BD et mangas", true, true, "manga"}, {"BD et mangas", true, false, "book"},
		{"BD et mangas", false, true, "book"}, {"Roman", true, true, "book"},
	} {
		b := profileEPUB(t, []string{tc.subject}, tc.fixed, tc.rtl)
		if got := depositKind(b, "epub", kinds); got != tc.want || mediaProfile(b, "book") != "book" {
			t.Errorf("%+v, suggestion %q, profil %q", tc, got, mediaProfile(b, "book"))
		}
		confirmed, e := depositBook(M{"book": b, "kind": "book"}, M{"extension": "epub"})
		if e != nil || confirmed["layoutHint"] != nil {
			t.Fatalf("suggestion conservée après confirmation %v %v", confirmed, e)
		}
		confirmed["id"] = "deposit:1"
		confirmed["genre"] = "Manga"
		if mediaProfile(confirmed, "book") != "book" {
			t.Fatal("choix de classement ignoré")
		}
	}
	for _, page := range []string{`<html><body><img src="p.jpg">`, `<body><img/></body>`, `<body><img src="p.jpg"/>` + strings.Repeat("x", 101) + `</body>`} {
		if picturePage([]byte(page)) {
			t.Errorf("faux positif sur %s", page)
		}
	}
}

func TestProfileEditionAndRights(t *testing.T) {
	base := M{"title": "Les îles", "genre": "Aventure", "isbn": "9782070368228", "author": "Lou Petit", "language": "fr", "seriesName": "Les mers", "seriesNumber": "1"}
	manga := combine(base, M{"rank": 3, "genre": "Manga"})
	view := func(kinds []string, choices ...M) M {
		return draftView(M{"extension": "epub", "metadata": encoded(base), "choices": encoded(choices)}, kinds)
	}
	kinds := depositKinds("epub", M{})
	if d := view(kinds, manga); d["kind"] != "manga" || d["baseKind"] != "book" || obj(d["book"])["genre"] != "Aventure" {
		t.Fatalf("même édition %v", d)
	}
	if d := view(kinds, manga, combine(manga, M{"genre": "BD"})); d["kind"] != "book" {
		t.Fatalf("ambiguïté %v", d)
	}
	for _, change := range []M{{"isbn": "9782221127483"}, {"isbn": ""}, {"rank": 2}, {"author": "John Smith"}, {"seriesName": "La montagne"}, {"seriesNumber": "2"}, {"language": "en"}} {
		if d := view(kinds, combine(manga, change)); d["kind"] != "book" {
			t.Errorf("autre édition %v: %v", change, d)
		}
	}
	rules := M{"book": "auto", "manga": "deny"}
	if d := view(depositKinds("epub", rules), manga); d["kind"] != "" {
		t.Errorf("profil interdit %v", d)
	}
	if depositKind(base, "epub", []string{"bd"}) != "" {
		t.Error("catégorie forcée sans preuve")
	}
	overrides := combine(manga, M{"mediaKind": "book", "archiveLabel": "book", "annotation": M{"category": "book"}})
	if allowLibraryFile(rules, M{}, "book", M{"data": encoded(overrides)}, "epub") {
		t.Error("les choix d’affichage changent les autorisations")
	}
	if visible(combine(manga, M{"preferred": "audio", "formats": []string{"audio"}}))["mediaKind"] != "audio" || visible(manga)["mediaKind"] != "manga" {
		t.Error("profil de la fiche publique")
	}
}
