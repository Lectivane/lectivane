package core

import (
	"encoding/xml"
	"os"
	"slices"
	"strings"
)

const wrongTorrentFormat = "Le format du fichier ne correspond pas à la demande. Vérifiez le contenu du torrent."

func torrentPayloadProfile(r, opts M) string {
	book := decode(r["data"])
	// With an unlinked search the provider label, not a title entered later
	// by the user, was the only available evidence of an illustrated edition.
	if strings.HasPrefix(str(r, "book_id"), "manual:") {
		book = nil
	}
	return torrentProfile(searchReference(book, r), M{"title": str(opts, "releaseTitle"), "ext": opts["ext"], "categoryHint": opts["categoryHint"]}, str(r, "format"))
}

// An announcement is only a hint. Check the actual extension again before
// reading from the client and after opening a shared folder or ZIP.
func checkTorrentPayload(r M, ext string) error {
	if r["source"] != "torrent" {
		return nil
	}
	opts := decode(r["options"])
	profile := torrentPayloadProfile(r, opts)
	tier := torrentFormatTier(profile, ext)
	if tier == torrentExcluded {
		return bad(wrongTorrentFormat)
	}
	title, rawExt := str(opts, "releaseTitle"), str(opts, "ext")
	formats := advertisedFormats(canonical(normalizeTorrentLabel(title)), rawExt)
	if yes(opts["automatic"]) {
		if tier == torrentManual && (ext != "epub" || !advertisesEPUB3(title, rawExt)) {
			return bad(wrongTorrentFormat)
		}
		if len(formats) != 1 {
			return bad(wrongTorrentFormat)
		}
	}
	if len(formats) > 0 && !slices.Contains(formats, ext) && !slices.Contains(formats, "zip") {
		return bad(wrongTorrentFormat)
	}
	return nil
}

func checkTorrentFile(r M, f *os.File) error {
	if r["source"] != "torrent" {
		return nil
	}
	ext := extension(f.Name())
	if err := checkTorrentPayload(r, ext); err != nil {
		return err
	}
	opts := decode(r["options"])
	if ext != "epub" || !advertisesEPUB3(str(opts, "releaseTitle"), str(opts, "ext")) {
		return nil
	}
	// Reuse the bounded EPUB reader. A matching filename or PK header
	// cannot establish the version declared by the OPF package.
	stat, err := f.Stat()
	if err != nil {
		return err
	}
	files, _, err := publicationFiles(f, ext, stat.Size(), false)
	if err != nil {
		return err
	}
	_, document := files.epubPackage()
	var pkg struct {
		XMLName xml.Name `xml:"package"`
		Version string   `xml:"version,attr"`
	}
	if xml.Unmarshal(document, &pkg) != nil || pkg.Version != "3.0" {
		return bad("Ce fichier ne correspond pas à la version EPUB 3 annoncée.")
	}
	return nil
}
