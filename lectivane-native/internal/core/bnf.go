package core

import (
	"context"
	"database/sql"
	"encoding/xml"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Dublin Core records from the BnF catalogue describe printed editions, not files.
type bnfResponse struct {
	XMLName     xml.Name `xml:"searchRetrieveResponse"`
	Diagnostics []struct {
		Message string `xml:"message"`
	} `xml:"diagnostics>diagnostic"`
	Rows []struct {
		ARK    string `xml:"recordIdentifier"`
		Record struct {
			Title        string   `xml:"title"`
			Authors      []string `xml:"creator"`
			Publisher    string   `xml:"publisher"`
			Date         string   `xml:"date"`
			Format       string   `xml:"format"`
			Identifiers  []string `xml:"identifier"`
			Descriptions []string `xml:"description"`
			Languages    []string `xml:"language"`
			Types        []string `xml:"type"`
		} `xml:"recordData>dc"`
	} `xml:"records>record"`
}

var bnfID = regexp.MustCompile(`^ark:/12148/(cb[0-9a-z]+)$`)
var bnfPages = regexp.MustCompile(`\b(\d+) p\.`)
var bnfRole = regexp.MustCompile(`(?i)(?:\s*\(|\.\s+)(auteur|autrice|auteure|illustrateur|illustratrice|éditeur|éditrice|traducteur|traductrice|préfacier|préfacière|adaptateur|adaptatrice|contributeur|contributrice)\b[^)]*(?:\)|$)`)
var bnfDates = regexp.MustCompile(` \(\d{1,4}[^)]*\).*$`)
var bnfGenre = regexp.MustCompile(`(?i) : (?:roman|récit|essai|nouvelle|roman policier|roman historique)$`)
var bnfSynopsis = regexp.MustCompile(`(?i)^(?:résumé|summary|présentation de l['’]éditeur|4e de couverture)\s*[:.-]\s*(.+)$`)

func (a *App) bnfSearch(ctx context.Context, q, lang string) ([]M, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	term := canonical(q)
	if term == "" {
		return nil, nil
	}
	query := `(bib.title all "` + term + `") or (bib.author all "` + term + `")`
	if id := isbn(q); id != "" {
		query = `bib.isbn all "` + id + `"`
	}
	params := url.Values{"version": {"1.2"}, "operation": {"searchRetrieve"}, "recordSchema": {"dublincore"}, "maximumRecords": {"16"}, "query": {query}}
	data, _, err := request(ctx, a.client, "https://catalogue.bnf.fr/api/SRU?"+params.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	return bnfBooks(data, lang)
}
func bnfBooks(data []byte, lang string) ([]M, error) {
	var response bnfResponse
	if xml.Unmarshal(data, &response) != nil || len(response.Diagnostics) > 0 {
		return nil, bad("Réponse inattendue du catalogue de la BnF.")
	}
	books := []M{}
	for _, row := range response.Rows {
		ref := bnfID.FindStringSubmatch(row.ARK)
		r := row.Record
		if len(ref) != 2 || (!slices.Contains(r.Types, "texte imprimé") && !slices.Contains(r.Types, "printed text")) {
			continue
		}
		title, _, _ := strings.Cut(r.Title, " / ")
		title = bnfGenre.ReplaceAllString(title, "")
		if strings.TrimSpace(title) == "" {
			continue
		}
		b := M{"id": "bnf:" + ref[1], "title": title, "publisher": r.Publisher, "year": r.Date, "formats": []string{"book"}, "language": langNames[code(r.Languages)], "provider": "BnF · Catalogue général"}
		bnfCredits(b, r.Authors, true)
		// Dublin Core descriptions can also be technical catalogue notes.
		for _, v := range r.Descriptions {
			if match := bnfSynopsis.FindStringSubmatch(cleanSynopsis(v)); len(match) > 1 {
				b["description"] = match[1]
				break
			}
		}
		for _, v := range r.Identifiers {
			if n := isbn(strings.TrimPrefix(v, "ISBN ")); n != "" {
				b["isbn"] = n
				break
			}
		}
		if m := bnfPages.FindStringSubmatch(r.Format); len(m) > 0 {
			b["pages"] = m[1]
		}
		if b = inLanguage(shape(b), lang); b != nil {
			books = append(books, b)
		}
	}
	return books, nil
}

// The SRU catalogue places roles either in parentheses or after a period.
// The old display form has already reversed surname and given name.
func bnfCredits(b M, credits []string, inverted bool) {
	var authors, translators, others []string
	for _, v := range credits {
		role := ""
		if m := bnfRole.FindStringSubmatch(v); m != nil {
			role = canonical(m[1])
		}
		name := strings.TrimSpace(bnfDates.ReplaceAllString(bnfRole.ReplaceAllString(v, ""), ""))
		if last, given, ok := strings.Cut(name, ", "); inverted && ok {
			name = given + " " + last
		}
		if name == "" {
			continue
		}
		switch role {
		case "", "auteur", "autrice", "auteure":
			authors = append(authors, name)
		case "traducteur", "traductrice":
			translators = append(translators, name)
		default:
			others = append(others, name)
		}
	}
	b["author"] = first(strings.Join(authors, ", "), "Auteur inconnu")
	if len(translators) > 0 {
		b["translator"] = limit(strings.Join(translators, ", "), 250)
	}
	if len(others) > 0 {
		b["contributors"] = limit(strings.Join(others, ", "), 250)
	}
}

// Update cached editions in place so existing shelf links, requests and
// library matches keep the same IDs after metadata normalization.
func repairDiscoveryMetadata(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT data FROM books WHERE
	(id LIKE 'bnf:%' AND instr(json_extract(data,'$.author'),'(')>0)
	OR id LIKE 'apple:%'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var changed []M
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			return err
		}
		b := decode(data)
		if strings.HasPrefix(str(b, "id"), "apple:") {
			if title := releaseTitle(str(b, "title")); title != str(b, "title") {
				b["title"] = title
				changed = append(changed, b)
			}
			continue
		}
		v := str(b, "author")
		if bnfRole.MatchString(v) {
			bnfCredits(b, strings.Split(v, ", "), false)
			changed = append(changed, b)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return saveBooks(tx, changed)
}
