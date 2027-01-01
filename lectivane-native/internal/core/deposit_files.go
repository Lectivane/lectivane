package core

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

var errDepositType = bad("Le contenu ne correspond pas au format du fichier.")
var pdfField = regexp.MustCompile(`/(Title|Author|Subject)\s*\(([^()\\\x00-\x1f]{1,400})\)`)
var depositSeparator = regexp.MustCompile(`\s+[-–—]\s+`)

func depositFile(f *os.File, name, ext string, size int64) (M, []byte, error) {
	head := make([]byte, min(8192, size))
	if _, e := f.ReadAt(head, 0); e != nil {
		return nil, nil, e
	}
	if e := validateFile(ext, head); e != nil {
		return nil, nil, e
	}
	b := M{}
	var cover []byte
	prefix := func(s string) bool { return bytes.HasPrefix(head, []byte(s)) }
	valid := false
	switch ext {
	case "epub", "cbz":
		var e error
		b, cover, e = depositArchive(f, ext, size)
		if e != nil {
			return nil, nil, e
		}
		valid = true
	case "pdf":
		// Only plain document information, no interpreter, scripts or embedded files.
		tail := make([]byte, min(size, 128<<10))
		if _, e := f.ReadAt(tail, size-int64(len(tail))); e != nil {
			return nil, nil, e
		}
		valid = prefix("%PDF-") && bytes.Contains(tail, []byte("%%EOF"))
		for _, buf := range [][]byte{head, tail} {
			for _, m := range pdfField.FindAllSubmatch(buf, 24) {
				if utf8.Valid(m[2]) {
					k := map[string]string{"Title": "title", "Author": "author", "Subject": "description"}[string(m[1])]
					b[k] = string(m[2])
				}
			}
		}
	case "cbr":
		valid = prefix("Rar!\x1a\x07\x00") || prefix("Rar!\x1a\x07\x01\x00")
	case "mobi", "azw3":
		valid = len(head) > 100 && string(head[60:68]) == "BOOKMOBI"
		if valid {
			off := int(binary.BigEndian.Uint32(head[78:82])) + 16
			valid = off >= 94 && off+24 <= len(head) && string(head[off:off+4]) == "MOBI"
			if valid && ext == "azw3" {
				valid = binary.BigEndian.Uint32(head[off+20:off+24]) >= 8
			}
		}
	case "fb2":
		d := xml.NewDecoder(bytes.NewReader(head))
		for {
			t, e := d.Token()
			if e != nil {
				break
			}
			if start, ok := t.(xml.StartElement); ok {
				valid = start.Name.Local == "FictionBook"
				break
			}
		}
	case "txt":
		valid = true
		// Check the whole file, not just a text prefix before binary bytes.
		buf := make([]byte, 64<<10)
		reader := io.NewSectionReader(f, 0, size)
		var pending int
		for {
			n, err := reader.Read(buf[pending:])
			data := buf[:pending+n]
			if bytes.IndexByte(data, 0) >= 0 {
				return nil, nil, errDepositType
			}
			pending = 0
			if err == nil {
				for i := len(data) - 1; i >= max(0, len(data)-3); i-- {
					if utf8.RuneStart(data[i]) {
						if !utf8.FullRune(data[i:]) {
							pending = len(data) - i
						}
						break
					}
				}
			}
			if !utf8.Valid(data[:len(data)-pending]) {
				return nil, nil, errDepositType
			}
			if pending > 0 {
				copy(buf, data[len(data)-pending:])
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, nil, err
			}
		}
		trim := bytes.TrimSpace(bytes.TrimPrefix(head, []byte("\xef\xbb\xbf")))
		if len(trim) == 0 || trim[0] == '<' || bytes.HasPrefix(trim, []byte("%PDF-")) {
			valid = false
		}
	case "mp3":
		valid = len(head) >= 10 && (prefix("ID3") || head[0] == 255 && head[1]&0xe6 == 0xe2)
	case "m4a", "m4b":
		valid = len(head) > 12 && string(head[4:8]) == "ftyp" && among(string(head[8:12]), "M4A ", "M4B ", "isom", "mp42", "mp41")
	case "flac":
		valid = prefix("fLaC")
	case "ogg", "opus":
		valid = prefix("OggS") && (bytes.Contains(head, []byte("OpusHead")) || ext == "ogg" && bytes.Contains(head, []byte("vorbis")))
	case "wav":
		valid = len(head) >= 12 && prefix("RIFF") && string(head[8:12]) == "WAVE"
	}
	if !valid {
		return nil, nil, errDepositType
	}
	stem := strings.ReplaceAll(strings.TrimSuffix(name, path.Ext(name)), "_", " ")
	for _, id := range isbnInLabel.FindAllString(stem, 8) {
		if n := releaseISBN(id); n != "" {
			b["isbn"] = first(str(b, "isbn"), n)
			stem = strings.Replace(stem, id, " ", 1)
			break
		}
	}
	stem = strings.Trim(stem, " -()[]")
	if str(b, "title") == "" {
		// Preserve the series prefix in "Gaston – Tome 4".
		if parts := depositSeparator.Split(stem, 2); len(parts) == 2 && !volumeTitle.MatchString(stem) && str(b, "author") == "" {
			b["author"], stem = parts[0], parts[1]
		}
		b["title"] = stem
	}
	if str(b, "title") == "" {
		b["title"] = first(str(b, "isbn"), "Sans titre")
	}
	out := depositFields(b)
	if ext == "epub" && b["layoutHint"] == "manga" {
		// This is an import suggestion. depositFields drops it on confirmation.
		out["layoutHint"] = "manga"
	}
	return out, cover, nil
}

// Check the first comic page without decoding the entire image.
func comicPage(data []byte) bool {
	cfg, typ, e := image.DecodeConfig(bytes.NewReader(data))
	return e == nil && among(typ, "jpeg", "png", "webp") && cfg.Width > 0 && cfg.Height > 0
}

func depositArchive(f *os.File, ext string, size int64) (M, []byte, error) {
	return inspectArchive(f, ext, size, false)
}

type archiveFiles map[string]*zip.File

// Bound the directory and individual reads for both deposits and torrent
// verification. No entry is extracted into the filesystem.
func publicationFiles(f *os.File, ext string, size int64, requireClear bool) (archiveFiles, string, error) {
	tail := make([]byte, min(size, 65557))
	if _, e := f.ReadAt(tail, size-int64(len(tail))); e != nil {
		return nil, "", e
	}
	i := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if i < 0 || len(tail)-i < 22 || binary.LittleEndian.Uint32(tail[i+12:]) > 8<<20 || binary.LittleEndian.Uint16(tail[i+10:]) > 20000 {
		return nil, "", errDepositType
	}
	z, err := zip.NewReader(f, size)
	if err != nil || len(z.File) > 20000 {
		return nil, "", errDepositType
	}
	files := archiveFiles{}
	var firstPage, order string
	for _, entry := range z.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name := entry.Name
		if !fs.ValidPath(name) || strings.Contains(name, "\\") || !entry.Mode().IsRegular() || len(name) > 1024 || entry.Flags&1 != 0 || files[name] != nil {
			return nil, "", errDepositType
		}
		if requireClear && (strings.EqualFold(name, "META-INF/encryption.xml") || strings.EqualFold(name, "META-INF/rights.xml")) {
			return nil, "", errDepositType
		}
		files[name] = entry
		if ext == "cbz" && among(extension(name), "png", "jpg", "jpeg", "webp") && !strings.HasPrefix(name, "__MACOSX/") {
			if key := natural(name); order == "" || key < order {
				firstPage, order = name, key
			}
		}
	}
	return files, firstPage, nil
}

func (files archiveFiles) read(name string, maxSize int64) []byte {
	item := files[name]
	if item == nil || item.UncompressedSize64 > uint64(maxSize) {
		return nil
	}
	r, e := item.Open()
	if e != nil {
		return nil
	}
	defer r.Close()
	data, e := readLimited(r, maxSize)
	if e != nil {
		return nil
	}
	return data
}

func (files archiveFiles) epubPackage() (string, []byte) {
	if string(files.read("mimetype", 128)) != "application/epub+zip" {
		return "", nil
	}
	var container struct {
		Roots []struct {
			File string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	if xml.Unmarshal(files.read("META-INF/container.xml", 128<<10), &container) != nil || len(container.Roots) == 0 {
		return "", nil
	}
	opf := container.Roots[0].File
	return opf, files.read(opf, 2<<20)
}

func inspectArchive(f *os.File, ext string, size int64, requireClear bool) (M, []byte, error) {
	files, firstPage, err := publicationFiles(f, ext, size, requireClear)
	if err != nil {
		return nil, nil, err
	}
	read := files.read
	if ext == "cbz" {
		if files["META-INF/container.xml"] != nil || files["mimetype"] != nil || firstPage == "" {
			return nil, nil, errDepositType
		}
		data := read(firstPage, 12<<20)
		if len(data) == 0 || !comicPage(data) {
			return nil, nil, errDepositType
		}
		var c struct{ Title, Series, Number, Writer, Penciller, Publisher, Summary, LanguageISO, Year, Genre, PageCount, GTIN, Manga string }
		for name := range files {
			if strings.EqualFold(name, "ComicInfo.xml") {
				_ = xml.Unmarshal(read(name, 1<<20), &c)
				break
			}
		}
		if strings.HasPrefix(strings.ToLower(c.Manga), "yes") {
			c.Genre = "Manga"
		}
		title := c.Title
		if c.Series != "" && volumeNumber(c.Number) != "" && !volumeTitle.MatchString(title) {
			title = strings.TrimSuffix(c.Series+" - Tome "+c.Number+" - "+title, " - ")
		}
		return M{"title": title, "author": first(c.Writer, c.Penciller), "seriesName": c.Series, "seriesNumber": c.Number, "publisher": c.Publisher, "year": c.Year, "description": c.Summary, "language": c.LanguageISO, "genre": c.Genre, "pages": c.PageCount, "isbn": releaseISBN(c.GTIN)}, jacketThumbnail(data), nil
	}
	opf, document := files.epubPackage()
	var pkg struct {
		XMLName xml.Name `xml:"package"`
		Info    struct {
			Title       string   `xml:"title"`
			Authors     []string `xml:"creator"`
			Year        string   `xml:"date"`
			Language    string   `xml:"language"`
			Publisher   string   `xml:"publisher"`
			Subjects    []string `xml:"subject"`
			Description string   `xml:"description"`
			IDs         []string `xml:"identifier"`
			Meta        []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"content,attr"`
				Prop  string `xml:"property,attr"`
				Text  string `xml:",chardata"`
			} `xml:"meta"`
		} `xml:"metadata"`
		Manifest []struct {
			ID    string `xml:"id,attr"`
			Href  string `xml:"href,attr"`
			Props string `xml:"properties,attr"`
			Media string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine struct {
			Direction string `xml:"page-progression-direction,attr"`
			Refs      []struct {
				ID     string `xml:"idref,attr"`
				Linear string `xml:"linear,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
	}
	if xml.Unmarshal(document, &pkg) != nil || len(pkg.Manifest) == 0 {
		return nil, nil, errDepositType
	}
	p := pkg.Info
	b := M{"title": p.Title, "author": strings.Join(p.Authors, ", "), "language": p.Language, "publisher": p.Publisher, "year": printingYear.FindString(p.Year), "genre": primaryGenre(p.Subjects), "description": p.Description}
	for _, v := range p.IDs {
		if n := releaseISBN(v); n != "" {
			b["isbn"] = n
			break
		}
	}
	var coverID string
	fixed := false
	for _, m := range p.Meta {
		switch first(m.Name, m.Prop) {
		case "rendition:layout":
			fixed = strings.TrimSpace(m.Text) == "pre-paginated"
		case "cover":
			coverID = m.Value
		case "calibre:series", "belongs-to-collection":
			b["seriesName"] = first(m.Value, m.Text)
		case "calibre:series_index", "group-position":
			b["seriesNumber"] = first(m.Value, m.Text)
		}
	}
	var pic []byte
	hasContent := false
	// Inspect a few spine pages only for a mixed comics shelf. Layout
	// alone cannot distinguish a manga from an illustrated novel.
	var pages map[string]string
	if fixed && pkg.Spine.Direction == "rtl" && mixedComics(p.Subjects) {
		pages = make(map[string]string)
	}
	for _, it := range pkg.Manifest {
		href, e := url.PathUnescape(it.Href)
		if e != nil {
			continue
		}
		name := path.Join(path.Dir(opf), href)
		if files[name] == nil {
			continue
		}
		if among(it.Media, "application/xhtml+xml", "text/html", "application/x-dtbook+xml") {
			hasContent = true
			if pages != nil && it.ID != "" {
				pages[it.ID] = name
			}
		}
		if pic == nil && strings.HasPrefix(it.Media, "image/") && (strings.Contains(" "+it.Props+" ", " cover-image ") || it.ID != "" && it.ID == coverID) {
			pic = read(name, 10<<20)
		}
	}
	if !hasContent {
		return nil, nil, errDepositType
	}
	if pages != nil {
		seen := map[string]bool{}
		illustrated := 0
		for _, ref := range pkg.Spine.Refs {
			name := pages[ref.ID]
			if name == "" || seen[name] || ref.Linear == "no" {
				continue
			}
			seen[name] = true
			if picturePage(read(name, 48<<10)) {
				illustrated++
			}
			if len(seen) == 5 {
				break
			}
		}
		if illustrated >= 3 && illustrated*4 >= len(seen)*3 {
			b["layoutHint"] = "manga"
		}
	}
	return b, jacketThumbnail(pic), nil
}

// Only inspect bounded XHTML from this archive. Never follow references
// or load the images, styles or scripts mentioned in the document.
func picturePage(data []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(data))
	body, picture, letters := false, false, 0
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Local == "body" {
				body = true
			}
			if body && among(v.Name.Local, "image", "img") {
				for _, a := range v.Attr {
					if among(a.Name.Local, "src", "href") && strings.TrimSpace(a.Value) != "" {
						picture = true
					}
				}
			}
		case xml.CharData:
			if body {
				letters += utf8.RuneCount(bytes.TrimSpace(v))
				if letters > 100 {
					return false
				}
			}
		case xml.EndElement:
			if body && v.Name.Local == "body" {
				return picture
			}
		}
	}
}
