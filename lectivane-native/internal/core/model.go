package core

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"golang.org/x/text/unicode/norm"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// M is used only for the existing JSON contract and provider records.
type M = map[string]any

//go:embed catalogue.json
var definitions []byte

type definitionsFile struct {
	Catalogue, Services, Layout, Destinations   []M
	Libraries, Targets                          []string
	Editions                                    map[string][]M
	SourceNames, OIDC, Scheduler, Webhook, Mail M
}

var defs definitionsFile
var definitionsByID = map[string]M{}

func init() {
	if err := json.Unmarshal(definitions, &defs); err != nil {
		panic(err)
	}
	for _, svc := range defs.Services {
		definitionsByID[str(svc, "id")] = svc
	}
	for _, book := range defs.Catalogue {
		if file := str(book, "illustration"); file != "" {
			illustrations = append(illustrations, illustration{file, str(book, "title"), str(book, "author")})
		}
	}
	if len(illustrations) == 0 {
		panic("illustration d’accueil manquante")
	}
}
func combine(parts ...M) M {
	m := M{}
	for _, p := range parts {
		maps.Copy(m, p)
	}
	return m
}
func obj(v any) M {
	if m, ok := v.(M); ok {
		return m
	}
	return M{}
}
func asList(v any) []any {
	switch l := v.(type) {
	case []any:
		return l
	case []string:
		out := make([]any, len(l))
		for i, s := range l {
			out[i] = s
		}
		return out
	case []M:
		out := make([]any, len(l))
		for i, m := range l {
			out[i] = m
		}
		return out
	}
	return nil
}
func stringsOf(v any) []string {
	list := []string{}
	for _, x := range asList(v) {
		if s := text(x); s != "" {
			list = append(list, s)
		}
	}
	return list
}
func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case []byte:
		return string(x)
	case json.Number:
		return x.String()
	}
	return ""
}
func str(m M, k string) string { return text(m[k]) }
func yes(v any) bool {
	if x, ok := v.(bool); ok {
		return x
	}
	switch text(v) {
	case "true", "1", "on":
		return true
	}
	return false
}
func number(v any) int64 { x, _ := strconv.ParseInt(text(v), 10, 64); return x }
func first(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
func limit(v any, n int) string {
	s := strings.TrimSpace(text(v))
	if len(s) < n {
		return s
	}
	r := []rune(s)
	return string(r[:min(len(r), n)])
}
func encoded(v any) string { b, _ := json.Marshal(v); return string(b) }
func decode(v any) M {
	var m M
	if json.Unmarshal([]byte(text(v)), &m) != nil || m == nil {
		return M{}
	}
	return m
}
func now() int64              { return time.Now().UnixMilli() }
func bad(s string) error      { return fail{400, s} }
func conflict(s string) error { return fail{409, s} }
func safeError(err error) string {
	if e, ok := err.(fail); ok {
		return e.msg
	}
	return "Connexion impossible. Vérifiez le serveur et ses réglages."
}
func rowsOf(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, q string, p ...any) ([]M, error) {
	rows, err := db.QueryContext(ctx, q, p...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	list := []M{}
	// Scan overwrites the slots. Only the values copied to each map escape.
	values := make([]any, len(names))
	slots := make([]any, len(names))
	for i := range slots {
		slots[i] = &values[i]
	}
	for rows.Next() {
		m := make(M, len(names))
		if err = rows.Scan(slots...); err != nil {
			return nil, err
		}
		for i, k := range names {
			m[k] = values[i]
		}
		list = append(list, m)
	}
	return list, rows.Err()
}
func (s *Store) query(ctx context.Context, q string, p ...any) ([]M, error) {
	return rowsOf(ctx, s.db, q, p...)
}
func (s *Store) one(ctx context.Context, q string, p ...any) (M, error) {
	list, err := s.query(ctx, q, p...)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fail{404, "Élément introuvable."}
	}
	return list[0], nil
}
func (s *Store) exec(ctx context.Context, q string, p ...any) error {
	_, err := s.writer.ExecContext(ctx, q, p...)
	return err
}
func (s *Store) config(id string) M {
	var raw string
	_ = s.db.QueryRow("SELECT config FROM services WHERE id=?", id).Scan(&raw)
	return decode(raw)
}

const upsertService = "INSERT INTO services(id,config) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET config=excluded.config"

func (s *Store) put(ctx context.Context, id string, c M) error {
	return s.exec(ctx, upsertService, id, encoded(c))
}
func enabled(c M, id string) bool {
	if b, ok := c["enabled"]; ok {
		return yes(b)
	}
	return yes(definitionsByID[id]["default"])
}
func (s *Store) on(id string) bool { return enabled(s.config(id), id) }
func canonical(s string) string {
	var b strings.Builder
	gap := false
	for _, r := range norm.NFD.String(strings.ReplaceAll(strings.ToLower(s), "œ", "oe")) {
		if unicode.Is(unicode.M, r) {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			gap = false
		} else {
			gap = true
		}
	}
	return b.String()
}
func workKey(b M) string {
	words := strings.Fields(canonical(str(b, "author")))
	slices.Sort(words)
	return canonical(str(b, "title")) + "|" + strings.Join(words, " ")
}

var isbnRE = regexp.MustCompile(`^(?:978|979)[0-9]{10}$|^[0-9]{9}[0-9X]$`)
var isbnClean = strings.NewReplacer("-", "", " ", "", "URN:ISBN:", "", "ISBN:", "")

func isbn(s string) string {
	s = isbnClean.Replace(strings.ToUpper(strings.TrimSpace(s)))
	if !isbnRE.MatchString(s) {
		return ""
	}
	if len(s) == 13 {
		return s
	}
	pre := "978" + s[:9]
	n := 0
	for i, r := range pre {
		n += int(r-'0') * (1 + 2*(i%2))
	}
	return fmt.Sprintf("%s%d", pre, (10-n%10)%10)
}
func shape(b M) M {
	if strings.HasPrefix(str(b, "id"), "apple:") {
		b["title"] = releaseTitle(str(b, "title"))
	}
	setSeries(b)
	for k, l := range map[string]int{"title": 300, "author": 250, "description": 2400, "year": 4, "language": 50, "publisher": 120, "genre": 80, "cover": 600, "provider": 60, "narrator": 200, "duration": 30, "pages": 9, "rating": 8} {
		if v := limit(b[k], l); v != "" {
			b[k] = v
		} else {
			delete(b, k)
		}
	}
	b["author"] = first(str(b, "author"), "Auteur inconnu")
	b["isbn"] = isbn(str(b, "isbn"))
	fs := stringsOf(b["formats"])
	if len(fs) == 0 {
		fs = []string{"book", "audio"}
	}
	b["formats"] = fs
	if !slices.Contains(fs, str(b, "preferred")) {
		b["preferred"] = fs[0]
	}
	return b
}
func visible(b M) M {
	b = combine(b)
	format := "book"
	if str(b, "preferred") == "audio" && !slices.Contains(stringsOf(b["formats"]), "book") {
		format = "audio"
	}
	b["mediaKind"] = mediaProfile(b, format)
	if ext := fileKind(obj(b["release"]), ""); among(ext, "cbz", "cbr") {
		b["archiveFormat"] = ext
	}
	if str(b, "opdsCover") != "" {
		b["cover"] = "/api/covers/" + str(b, "id")
	}
	for _, k := range []string{"release", "opdsCover", "readerId", "opdsFiles"} {
		delete(b, k)
	}
	return b
}
func (s *Store) book(ctx context.Context, id string) (M, error) {
	var raw string
	if err := s.db.QueryRowContext(ctx, "SELECT data FROM books WHERE id=?", id).Scan(&raw); err != nil {
		return nil, fail{404, "Livre introuvable."}
	}
	return decode(raw), nil
}
func saveBooks(tx *sql.Tx, books []M) error {
	stmt, err := tx.Prepare(`INSERT INTO books(id,data,work,isbn,updated) VALUES(?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET data=excluded.data,work=excluded.work,isbn=excluded.isbn,updated=excluded.updated WHERE books.data<>excluded.data`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, b := range books {
		if str(b, "id") == "" || str(b, "title") == "" {
			return bad("Notice incomplète.")
		}
		if _, err = stmt.Exec(str(b, "id"), encoded(b), workKey(b), isbn(str(b, "isbn")), now()); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) saveBooks(ctx context.Context, b []M) error {
	return s.write(ctx, func(tx *sql.Tx) error { return saveBooks(tx, b) })
}
func (s *Store) policy(id int64) M {
	var rules string
	var daily int64
	_ = s.db.QueryRow("SELECT rules,daily FROM policies WHERE user_id=?", id).Scan(&rules, &daily)
	return M{"daily": daily, "rules": decode(rules)}
}
func (s *Store) language(uid int64) string {
	var lang string
	_ = s.db.QueryRow("SELECT language FROM reading_languages WHERE user_id=?", uid).Scan(&lang)
	return first(lang, "any")
}
func (s *Store) recipient(id int64) M {
	var address, device string
	var automatic bool
	_ = s.db.QueryRow("SELECT address,device,automatic FROM recipients WHERE user_id=?", id).Scan(&address, &device, &automatic)
	return M{"address": address, "device": device, "automatic": automatic}
}
