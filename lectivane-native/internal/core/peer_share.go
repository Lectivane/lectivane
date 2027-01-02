package core

import (
	"context"
	"database/sql"
	"errors"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

const peerPath = "/api/peer/v1/"
const peerLimit = 100

var peerKey = regexp.MustCompile("^lvshare_[0-9a-f]{64}$")
var peerRef = regexp.MustCompile("^[0-9a-f]{64}$")

// An independent grant can further restrict local sharing, never turn it on.
func (a *App) shareLocalFiles() bool {
	return a.ownerID.Load() == 0 || yes(a.config("communityLocal")["shareFiles"])
}

func (a *App) peerGrants(ctx context.Context, u user, b M) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	var token string
	if b != nil {
		switch str(b, "action") {
		case "create":
			name := strings.TrimSpace(str(b, "label"))
			files, ok := b["files"].(bool)
			if !ok || name == "" || len([]rune(name)) > 64 || strings.ContainsAny(name, "<>\r\n") {
				return nil, invalid
			}
			if files && !a.shareLocalFiles() {
				return nil, forbidden
			}
			token = "lvshare_" + random()
			err := a.write(ctx, func(tx *sql.Tx) error {
				var id int64
				e := tx.QueryRow(`INSERT INTO library_shares(label,token_hash,files,created)
      SELECT ?,?,?,? WHERE (SELECT count(*) FROM library_shares)<50 ON CONFLICT DO NOTHING RETURNING id`, name, digest(token), files, now()).Scan(&id)
				if e == sql.ErrNoRows {
					return conflict("Nom déjà utilisé ou limite de 50 clés atteinte.")
				}
				if e != nil {
					return e
				}
				return logEvent(tx, u.ID, "Clé de partage créée", text(id))
			})
			if err != nil {
				return nil, err
			}
		case "revoke":
			id := number(b["id"])
			if id <= 0 || !yes(b["confirm"]) {
				return nil, invalid
			}
			err := a.write(ctx, func(tx *sql.Tx) error {
				res, e := tx.Exec("DELETE FROM library_shares WHERE id=?", id)
				if e != nil {
					return e
				}
				if n, e := res.RowsAffected(); e != nil || n != 1 {
					return missing
				}
				return logEvent(tx, u.ID, "Clé de partage révoquée", text(id))
			})
			if err != nil {
				return nil, err
			}
		default:
			return nil, invalid
		}
	}
	list, err := a.query(ctx, "SELECT id,label,files FROM library_shares ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	return M{"html": peerPanel(a.interfaceLanguage(ctx, u), list, a.shareLocalFiles(), token)}, nil
}

func peerPanel(lang string, grants []M, local bool, token string) string {
	p := panel{lang: lang}
	if token != "" {
		p.WriteString(`<div role="status">`)
		p.paragraph("Copiez cette clé maintenant. Elle ne sera plus affichée.")
		p.field("peerKey", "Clé de partage", "text", token, `readonly autocomplete="off" spellcheck="false"`)
		p.note("Transmettez cette clé et l’adresse de votre serveur en privé. Le destinataire les utilisera pour ajouter Lectivane à ses bibliothèques. Toute personne qui possède la clé a les mêmes droits.")
		p.WriteString(`</div>`)
		p.WriteString(`<div class="actions">`)
		p.primary("peerCopy", "Copier", "Copy", "")
		p.button("peerShares", "Gérer les clés", "Settings2", "")
		p.WriteString("</div>")
		return p.String()
	}
	p.paragraph("Créez une clé par serveur Lectivane. Chaque clé donne accès aux fiches de tous vos livres locaux disponibles, y compris les prochains ajouts.")
	p.note("Vos comptes et les catalogues des bibliothèques connectées restent privés.")
	p.WriteString(`<form data-form="peerGrant">`)
	p.field("label", "Nom du serveur destinataire", "text", "", `required maxlength="64" autocomplete="off" placeholder="`+p.label("Ex. Club de lecture")+`"`)
	if local {
		p.check("files", "Autoriser aussi le téléchargement des fichiers", false)
	} else {
		p.note("Seules les fiches seront partagées. Pour proposer aussi les fichiers, activez leur partage dans Communauté → Bibliothèques → Accès de mes lecteurs avant de créer la clé.")
	}
	p.primary("", "Créer une clé", "KeyRound", "")
	p.WriteString("</form>")
	if len(grants) > 0 {
		p.paragraph("Révoquer une clé bloque les prochains accès. Les fiches et les fichiers déjà récupérés restent sur l’autre serveur.")
	}
	for _, g := range grants {
		scope := "Fiches uniquement"
		if number(g["files"]) != 0 {
			scope = "Fiches et fichiers"
			if !local {
				scope = "Fiches uniquement · fichiers suspendus"
			}
		}
		p.WriteString(`<form data-form="peerRevoke" data-id="` + text(g["id"]) + `"><div class="actions"><strong>` + html.EscapeString(str(g, "label")) + `</strong><small>` + p.label(scope) + `</small>`)
		p.primary("", "Révoquer", "Trash2", "")
		p.WriteString("</div></form>")
	}
	return p.String()
}

type peerPage struct {
	Source string     `json:"source"`
	Files  bool       `json:"files"`
	Items  []peerBook `json:"items"`
	Next   string     `json:"next,omitempty"`
}
type peerBook struct {
	Ref      string            `json:"ref"`
	Format   string            `json:"format"`
	Ext      string            `json:"ext"`
	Size     int64             `json:"size"`
	Cover    bool              `json:"cover,omitempty"`
	Category string            `json:"category"`
	Fields   map[string]string `json:"fields"`
}

// Only scalar bibliographic fields may cross the boundary, in either direction.
var peerFields = []string{"title", "author", "isbn", "year", "language", "description", "seriesName", "seriesNumber", "genre", "publisher", "narrator", "duration", "pages"}

const peerQuery = ` FROM checksums c JOIN requests r ON r.id=c.request_id
 JOIN library l ON l.origin='local' AND l.book_id=r.book_id AND l.format=r.format
 JOIN books b ON b.id=l.book_id
 LEFT JOIN library_editions e ON e.origin='local' AND e.book_id=l.book_id AND e.format=l.format
 WHERE r.status='done' AND r.filename<>'' AND r.bytes>0 AND r.category!='review'
 AND r.format IN ('book','audio')`

// A shared catalogue is never built from cached remote holdings or personal marks.
func (a *App) peerCatalogue(ctx context.Context, after string, files bool) (peerPage, error) {
	page := peerPage{Source: digest("peer:" + a.instance), Files: files, Items: []peerBook{}}
	if after != "" && !peerRef.MatchString(after) {
		return page, invalid
	}
	// Pick the same file as the download endpoint for each distinct digest.
	rows, err := a.query(ctx, `WITH page AS (SELECT min(r.id) AS id,c.digest`+
		peerQuery+` AND c.digest>? GROUP BY c.digest ORDER BY c.digest LIMIT ?)
 SELECT r.id,r.book_id,r.format,r.category,r.filename,r.bytes,c.digest,b.data,
 e.data AS edition,e.revision,EXISTS(SELECT 1 FROM deposit_covers d WHERE d.book_id=r.book_id) AS cover`+
		peerQuery+` AND r.id IN (SELECT id FROM page) ORDER BY c.digest`, after, peerLimit+1)
	if err != nil || len(rows) == 0 {
		return page, err
	}
	root, err := os.OpenRoot(a.cfg.Downloads)
	if err != nil {
		return page, err
	}
	defer root.Close()
	if len(rows) > peerLimit {
		rows = rows[:peerLimit]
		page.Next = str(rows[peerLimit-1], "digest")
	}
	for _, row := range rows {
		name, format, ref := str(row, "filename"), str(row, "format"), str(row, "digest")
		ext := extension(name)
		if !peerRef.MatchString(ref) || !compatible(format, ext) || ext == "zip" || !filepath.IsLocal(name) || filepath.Base(name) != name {
			continue
		}
		info, e := root.Lstat(name)
		if e != nil || !info.Mode().IsRegular() || info.Size() != number(row["bytes"]) {
			continue
		}
		b := decode(row["data"])
		applyEdition(b, decode(row["edition"]), format, str(row, "revision"))
		fields := map[string]string{}
		for _, k := range peerFields {
			if s := limit(b[k], 2400); s != "" {
				fields[k] = s
			}
		}
		if fields["title"] == "" {
			continue
		}
		item := peerBook{Ref: ref, Format: format, Category: requestKind(row), Fields: fields, Cover: number(row["cover"]) != 0}
		if files {
			item.Ext = ext
			item.Size = info.Size()
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

func (a *App) servePeer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if err := a.peerRead(w, r); err != nil {
		if _, ok := errors.AsType[fail](err); !ok {
			err = fail{500, "Catalogue indisponible."}
		}
		problem(w, err)
	}
}

func (a *App) peerRead(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	token := r.Header.Get("X-Api-Key")
	var files bool
	if !peerKey.MatchString(token) || a.db.QueryRowContext(ctx, "SELECT files FROM library_shares WHERE token_hash=?", digest(token)).Scan(&files) != nil {
		return unauthorized
	}
	files = files && a.shareLocalFiles()
	kind, ref := chi.URLParam(r, "kind"), chi.URLParam(r, "ref")
	if ref == "" {
		page, err := a.peerCatalogue(ctx, r.URL.Query().Get("after"), files)
		if err != nil {
			return err
		}
		send(w, http.StatusOK, page)
		return nil
	}
	if !peerRef.MatchString(ref) || !among(kind, "file", "cover") {
		return missing
	}
	if kind == "file" && !files {
		return forbidden
	}
	if kind == "cover" {
		var pic []byte
		if a.db.QueryRowContext(ctx, "SELECT (SELECT jpeg FROM deposit_covers WHERE book_id=r.book_id)"+peerQuery+" AND c.digest=? LIMIT 1", ref).Scan(&pic) != nil || len(pic) == 0 {
			return missing
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(pic)
		return nil
	}
	row, err := a.one(ctx, "SELECT r.id,r.bytes,r.filename,r.format"+peerQuery+" AND c.digest=? ORDER BY r.id LIMIT 1", ref)
	if err != nil {
		return missing
	}
	ext := extension(str(row, "filename"))
	if ext == "zip" || !compatible(str(row, "format"), ext) {
		return missing
	}
	if !a.rate(r, "peer:"+digest(token), 120, time.Minute) {
		return slowDown
	}
	file, err := a.verified(ctx, row)
	if err != nil {
		return err
	}
	defer file.Close()
	// Never reveal the local path or the requester's original file name.
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "book."+ext, time.Time{}, file)
	return nil
}
