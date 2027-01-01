package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var (
	bookCover    = regexp.MustCompile(`/opds/([1-9]\d{0,18})/(?:cover|thumbnail)/?$`)
	calibreCover = regexp.MustCompile(`/opds/cover(?:_\d+_\d+)?/([1-9]\d{0,18})/?$`)
	komgaCover   = regexp.MustCompile(`/api/v1/books/([a-zA-Z0-9_-]{1,100})/thumbnail/?$`)
	numeric      = regexp.MustCompile(`^[1-9]\d{0,18}$`)
	komgaKey     = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)
)

type entry struct {
	Book   json.RawMessage `json:"book"`
	Format string          `json:"format"`
	Origin string          `json:"origin"`
	Path   string          `json:"readerPath,omitempty"`
}

func readerPath(origin string, id json.RawMessage, cover string) string {
	origin = connector(origin)
	if origin == "kavita" {
		var k struct{ Library, Series, Chapter json.Number }
		if json.Unmarshal(id, &k) == nil && numeric.MatchString(k.Library.String()) && numeric.MatchString(k.Series.String()) && numeric.MatchString(k.Chapter.String()) {
			return fmt.Sprintf("library/%s/series/%s/chapter/%s", k.Library, k.Series, k.Chapter)
		}
		return ""
	}
	re, valid := bookCover, numeric
	switch origin {
	case "jellyfin":
		var value string
		if json.Unmarshal(id, &value) == nil && jellyKey(value) != "" {
			return "web/#/details?id=" + jellyKey(value)
		}
		return ""
	case "audiobookshelf":
		var key string
		if json.Unmarshal(id, &key) == nil && komgaKey.MatchString(key) {
			return "item/" + key
		}
		return ""
	case "komga":
		re, valid = komgaCover, komgaKey
	case "calibre":
		re = calibreCover
	case "grimmory", "bookorbit":
	default:
		return ""
	}
	var key string
	if len(id) > 0 && id[0] == '"' {
		_ = json.Unmarshal(id, &key)
	} else if numeric.Match(id) {
		key = string(id)
	}
	if key == "" && cover != "" {
		u, err := url.Parse(cover)
		if err != nil {
			return ""
		}
		if m := re.FindStringSubmatch(u.Path); len(m) > 0 {
			key = m[1]
		}
	}
	if valid.MatchString(key) {
		return "book/" + key
	}
	return ""
}

// Never pass remote OPDS URLs, private source information or file IDs to a browser.
func (e *entry) prepare() error {
	var b map[string]json.RawMessage
	if err := json.Unmarshal(e.Book, &b); err != nil {
		return err
	}
	var id, cover string
	_ = json.Unmarshal(b["opdsCover"], &cover)
	_ = json.Unmarshal(b["id"], &id)
	if !strings.Contains(id, ":") || strings.HasPrefix(id, e.Origin+":") {
		e.Path = readerPath(e.Origin, b["readerId"], cover)
	}
	if cover != "" {
		b["cover"], _ = json.Marshal("/api/covers/" + id)
	}
	for _, k := range []string{"release", "opdsCover", "readerId", "opdsFiles"} {
		delete(b, k)
	}
	var err error
	e.Book, err = json.Marshal(b)
	return err
}

// One bounded snapshot. Versions cover the current reader's own marks and all shared catalogues.
// Checking revision and scanning books inside one transaction avoids mixed-version responses.
func (s *Store) library(ctx context.Context, uid int64, known string) (string, []byte, error) {
	return s.libraryView(ctx, uid, known, archiveView{})
}

func (s *Store) libraryView(ctx context.Context, uid int64, known string, view archiveView) (string, []byte, error) {
	personal := "personal:" + strconv.FormatInt(uid, 10)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	var shared, own int64
	if err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(CASE WHEN origin NOT LIKE 'personal:%' THEN revision ELSE 0 END),0),coalesce(sum(CASE WHEN origin=? THEN revision ELSE 0 END),0) FROM library_versions`, personal).Scan(&shared, &own); err != nil {
		return "", nil, err
	}
	ver := digest(fmt.Sprintf("%s:%d:%d:%d", s.instance, uid, shared, own))
	if !view.changed(ver) && ver == known {
		return ver, nil, nil
	}

	key := "shared:" + strconv.FormatInt(shared, 10)
	s.libraryMu.Lock()
	if s.lastVersion != key {
		var sharedArchives []archiveHint
		data, idx, err := inventoryBytes(ctx, tx, "", &sharedArchives)
		if err != nil {
			s.libraryMu.Unlock()
			return "", nil, err
		}
		s.lastVersion, s.lastData, s.lastIndex = key, data, idx
		s.lastArchives = sharedArchives
	}
	data, index, sharedArchives := s.lastData, s.lastIndex, s.lastArchives
	s.libraryMu.Unlock()
	view.project(sharedArchives)
	if own == 0 {
		if ver == known {
			return ver, nil, nil
		}
		return ver, data, nil
	}
	var privateArchives []archiveHint
	marks, positions, e := inventoryBytes(ctx, tx, personal, &privateArchives)
	if e != nil {
		return "", nil, e
	}
	view.project(privateArchives)
	if ver == known {
		return ver, nil, nil
	}
	if len(positions) == 0 {
		return ver, data, nil
	}
	if len(index) == 0 {
		return ver, marks, nil
	}
	// Preserve the original descending insertion order across private and shared entries.
	var buf bytes.Buffer
	buf.Grow(len(data) + len(marks))
	buf.WriteByte('[')
	i, j := 0, 0
	for i < len(index) || j < len(positions) {
		if i+j > 0 {
			buf.WriteByte(',')
		}
		if j == len(positions) || i < len(index) && index[i].id > positions[j].id {
			end := i + 1
			for end < len(index) && (j == len(positions) || index[end].id > positions[j].id) {
				end++
			}
			buf.Write(data[index[i].start:index[end-1].end])
			i = end
		} else {
			buf.Write(marks[positions[j].start:positions[j].end])
			j++
		}
	}
	buf.WriteByte(']')
	return ver, buf.Bytes(), nil
}

type offset struct {
	id         int64
	start, end int
}

func inventoryBytes(ctx context.Context, tx *sql.Tx, personal string, archives *[]archiveHint) ([]byte, []offset, error) {
	var params []any
	where := "l.origin NOT LIKE 'personal:%'"
	if personal != "" {
		where = "l.origin=?"
		params = []any{personal}
	}
	var idx []offset
	var copies copyIndex
	if personal == "" {
		var err error
		copies, err = indexCopies(ctx, tx)
		if err != nil {
			return nil, nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.rowid,coalesce(p.data,b.data),l.format,l.origin,p.path,e.data,e.revision,
	 (SELECT extension FROM library_files f WHERE f.origin=l.origin AND f.book_id=b.id
	    AND f.format=l.format AND l.format='book' AND extension IN ('cbz','cbr') ORDER BY extension DESC LIMIT 1)
	 FROM library l JOIN books b ON b.id=l.book_id
	 LEFT JOIN library_editions e ON (e.origin,e.book_id,e.format)=(l.origin,l.book_id,l.format)
	 LEFT JOIN library_public p ON p.book_id=b.id AND b.id LIKE l.origin||':%' WHERE `+where+" ORDER BY l.rowid DESC", params...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var buf bytes.Buffer
	buf.WriteByte('[')
	for rows.Next() {
		var rec entry
		var pos offset
		var data []byte
		var direct, archive, correction, revision sql.NullString
		if err = rows.Scan(&pos.id, &data, &rec.Format, &rec.Origin, &direct, &correction, &revision, &archive); err != nil {
			return nil, nil, err
		}
		rec.Book = data
		if direct.Valid {
			rec.Path = direct.String
		} else if err = rec.prepare(); err != nil {
			return nil, nil, err
		}
		if !correction.Valid || rec.Origin == "local" {
			copies.project(&rec)
		}
		// Old public snapshots predate mediaKind. Derive it once when
		// rebuilding the inventory, after applying copy and edition data.
		var b M
		cachedProfile := direct.Valid && bytes.Contains(rec.Book, []byte(`"mediaKind":`)) && !bytes.Contains(rec.Book, []byte(`"copyCategory":`))
		if correction.Valid || archive.Valid || rec.Format == "book" && !cachedProfile {
			b = decode(string(rec.Book))
		}
		if correction.Valid {
			applyEdition(b, decode(correction.String), rec.Format, revision.String)
		}
		if archive.Valid {
			// Only expose the extension and a stable group. File links and OPDS
			// credentials must stay on the server, including for cached records.
			b["archiveFormat"] = archive.String
			key := first(str(b, "seriesId"), canonical(str(b, "seriesName")))
			if key == "" {
				b["archiveLegacyGroup"] = digest(rec.Origin + ":")
				key = "book:" + str(b, "id")
			}
			b["archiveGroup"] = digest(rec.Origin + ":" + key)
			*archives = append(*archives, archiveKeys(rec.Origin, b))
		}
		if b != nil {
			b["mediaKind"] = mediaProfile(b, rec.Format)
			rec.Book = []byte(encoded(b))
		}
		if buf.Len() > 1 {
			buf.WriteByte(44)
		}
		pos.start = buf.Len()
		buf.WriteString(`{"book":`)
		buf.Write(rec.Book)
		buf.WriteString(`,"format":`)
		buf.WriteString(encoded(rec.Format))
		buf.WriteString(`,"origin":`)
		buf.WriteString(encoded(rec.Origin))
		if rec.Path != "" {
			buf.WriteString(`,"readerPath":`)
			buf.WriteString(encoded(rec.Path))
		}
		buf.WriteByte(125)
		pos.end = buf.Len()
		idx = append(idx, pos)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	buf.WriteByte(']')
	return buf.Bytes(), idx, nil
}
