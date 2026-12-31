package core

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

type ticket struct {
	request, user, until        int64
	book, format, query, volume string
	data                        M
	direct, distant, confirm    bool
}
type selection struct {
	id     int64
	direct bool
	data   M
}
type candidate struct {
	row    M
	score  int
	strict bool
}

func (a *App) issue(t ticket) string {
	a.lock.Lock()
	defer a.lock.Unlock()
	if len(a.tickets) >= 5000 {
		for k := range a.tickets {
			delete(a.tickets, k)
			break
		}
	}
	key := random()
	t.until = now() + 900000
	a.tickets[key] = t
	return key
}
func (a *App) consume(key string, uid, id int64) (ticket, error) {
	a.lock.Lock()
	defer a.lock.Unlock()
	t, ok := a.tickets[key]
	if !ok || t.until < now() || t.user != uid || t.request != id {
		return ticket{}, bad("Sélection expirée. Relancez la recherche.")
	}
	delete(a.tickets, key)
	return t, nil
}

var mediaBook = regexp.MustCompile(`\b(epub|azw3|mobi|pdf|cbz|cbr|fb2|txt|e ?books?|livre numerique)\b`)
var mediaAudio = regexp.MustCompile(`\b(mp3|m4b|m4a|flac|ogg|opus|wav|audio|audiobooks?|audible)\b`)
var suspicious = regexp.MustCompile(`\b(exe|msi|cmd|bat|scr|bdrip|webrip|1080p|2160p)\b`)

// A release group after a bracketed format is not part of the title.
var releaseGroup = regexp.MustCompile(`(?i)(\[(?:epub|mobi|pdf|azw3|m4b|mp3|cbz|cbr)\])\s*-\s*g11\s*$`)
var sequence = regexp.MustCompile(`\b(?:(?:tome|vol|volume|part|partie|t) *)?\d{1,2}\b`)
var allowedNoise = regexp.MustCompile(`\b(?:epub|mobi|azw3|fb2|pdf|cbz|cbr|txt|m4b|mp3|m4a|flac|ogg|opus|wav|zip|rar|livres?|e ?books?|audio|audiobooks?|audible|audiolib|unabridged|version|edition|retail|numerique|texte|integral|v\d+|\d{3,4}(?:kbps|k)?|kbps|stereo|mono)\b`)
var quality = map[string]int{"epub": 22, "azw3": 14, "mobi": 12, "pdf": 10, "cbz": 10, "cbr": 9, "fb2": 8, "txt": 2, "m4b": 22, "m4a": 15, "mp3": 14, "flac": 12, "ogg": 8, "opus": 8, "wav": 8}

func hasWords(label, s string) bool { return s != "" && strings.Contains(" "+label+" ", " "+s+" ") }
func assessText(book, r M, format, q, preferred string) (candidate, bool) {
	if excludesComic(book, r, format) {
		return candidate{}, false
	}
	title, author, identifier := identifiedTitle(book, format)
	label := releaseLabel(r)
	title = releaseKey(titleInLabel(label, title, book, format))
	label = releaseKey(label)
	ext := str(r, "ext")
	if r["source"] == "torrent" {
		ext = epubVersion.ReplaceAllString(strings.ToLower(strings.TrimPrefix(ext, ".")), "epub")
	}
	full := canonical(label + " " + ext + " " + str(r, "author"))
	categories := stringsOf(r["categories"])
	isAudio := mediaAudio.MatchString(full) || slices.Contains(categories, "3030")
	isBook := mediaBook.MatchString(full) || slices.Contains(categories, "7020") || slices.Contains(categories, "7030")
	if label == "" || suspicious.MatchString(full) || format == "book" && isAudio || format == "audio" && isBook {
		return candidate{}, false
	}
	same, different := isbnSignals(label, identifier)
	known := yes(r["known"]) && r["source"] == "web"
	if !known && different {
		return candidate{}, false
	}
	titleMatch := hasWords(label, title)
	refined := false
	if title != "" && !titleMatch && !same && !known {
		alternative, _ := withoutAuthor(canonical(q), author)
		if len([]rune(alternative)) < 2 || remainingText(alternative, book, format) == "" || !hasWords(label, alternative) {
			return candidate{}, false
		}
		title, titleMatch, refined = alternative, true, true
	}
	extra, authorMatch := withoutAuthor(withoutPhrase(full, title), author)
	if authorMatch && str(r, "author") != "" {
		if _, ok := withoutAuthor(canonical(str(r, "author")), author); ok {
			extra, _ = withoutAuthor(extra, author)
		}
	}
	if same && !known {
		// An ISBN may be the only identification. Never allow it to
		// conceal the name of another author, sequel or collection.
		extra = canonical(isbnInLabel.ReplaceAllString(extra, " "))
	}
	if title != "" && !known && !same && (!titleMatch || !authorMatch) {
		return candidate{}, false
	}
	lang := code(r["language"])
	langs := map[string]bool{}
	for word := range strings.FieldsSeq(extra) {
		if k := code(word); k != "" && word != "de" {
			langs[k] = true
			extra = strings.ReplaceAll(" "+extra+" ", " "+word+" ", " ")
		}
	}
	if lang == "" && len(langs) == 1 {
		for k := range langs {
			lang = k
		}
	}
	if len(langs) > 1 || len(langs) > 0 && lang != "" && !langs[lang] {
		lang = ""
	}
	if ext == "" {
		for word := range strings.FieldsSeq(full) {
			if quality[word] > 0 && compatible(format, word) {
				ext = word
				break
			}
		}
	}
	tome := !known && sequence.MatchString(extra)
	// With a linked book, an unexplained subtitle or a different volume
	// is not a match. Searches without a book remain free-form.
	if title != "" && !known && (tome || notAnEdition.MatchString(extra) ||
		((same || among(str(r, "source"), "torrent", "usenet")) && remainingText(extra, book, format) != "")) {
		return candidate{}, false
	}
	strict := known || same || !refined && titleMatch && authorMatch && strings.TrimSpace(allowedNoise.ReplaceAllString(extra, "")) == ""
	if !isBook && !isAudio && str(r, "format") != format || r["source"] == "torrent" && r["seeds"] != nil && number(r["seeds"]) <= 0 || tome {
		strict = false
	}
	if !known && notAnEdition.MatchString(extra) {
		strict = false
	}
	score := 50 + quality[ext]
	match := "À vérifier"
	if titleMatch {
		score += 45
		match = "Titre et auteur"
	}
	if authorMatch {
		score += 40
	}
	if strict {
		score += 300
	}
	if known {
		score += 20
		match = "Édition liée"
	}
	if refined {
		match = "Titre affiné et auteur"
		score -= 25
	}
	if same {
		score += 100
		match = "ISBN identique"
	}
	if tome {
		score = 10
		match = "Tome à vérifier"
	}
	if lang == preferred {
		score += 35
	} else if lang != "" && preferred != "any" {
		score -= 25
	}
	score += min(16, int(number(r["seeds"])))
	return candidate{M{"match": match, "language": lang, "ext": ext}, score, strict}, true
}

// A file name can supply a filter hint but must never override the extension
// used for checking the transfer or the capabilities of an e-reader.
var offerTypeHint = regexp.MustCompile(`(?i)\b(?:epub|zip|pdf|mobi|azw3|m4b|mp3|flac|cbz|cbr|opus|m4a|ogg|txt|fb2|wav)\b`)

func missingOfferAuthor(book M, format, title string) string {
	name := first(str(obj(book[format+"Edition"]), "author"), str(book, "author"))
	key := canonical(name)
	if key == "" || key == "auteur inconnu" {
		return ""
	}
	label := canonical(title)
	for part := range strings.FieldsSeq(key) {
		if utf8.RuneCountInString(part) > 1 && !hasWords(label, part) {
			return name
		}
	}
	return ""
}

// Compute presentation only after checking the source and permissions. Never
// change candidate ranking, the download ticket or eligibility for automation.
func annotateOffer(book M, format string, row M) {
	ext := str(row, "ext")
	if ext == "" {
		ext = offerTypeHint.FindString(str(row, "name"))
	}
	if yes(row["epub3"]) {
		row["type"] = "EPUB 3"
	} else if ext != "" {
		row["type"] = strings.ToUpper(ext)
	}
	match := str(row, "match")
	if !among(match, "ISBN identique", "Édition liée") {
		if author := missingOfferAuthor(book, format, first(str(row, "title"), str(row, "name"))); author != "" {
			row["checkAuthor"] = author
		}
	}
	if row["source"] == "torrent" && row["reliable"] != nil {
		row["strongMatch"] = yes(row["reliable"]) && !yes(row["otherFormat"])
	} else if !yes(row["otherFormat"]) && among(match, "Titre et auteur", "ISBN identique") {
		row["strongMatch"] = true
	}
	if yes(row["otherFormat"]) || yes(row["distant"]) || yes(row["review"]) && yes(row["direct"]) {
		row["requireAck"] = true
	}
}

func (a *App) offers(ctx context.Context, u user, b M, id int64, suggest bool) (any, error) {
	owner := u.ID
	var existing M
	format, key := str(b, "format"), limit(b["id"], 180)
	lang := a.language(owner)
	if id != 0 {
		req, e := a.requestRow(ctx, id)
		if e != nil {
			return nil, e
		}
		owner = number(req["user_id"])
		if !canHandle(u, req) && !a.canChooseWaiting(u, req) {
			return nil, forbidden
		}
		existing = req
		format = str(req, "format")
		key = str(req, "book_id")
		lang = first(str(req, "language"), "any")
	}
	if !among(format, "book", "audio") {
		return nil, invalid
	}
	book := M{}
	if key != "" {
		var e error
		book, e = a.book(ctx, key)
		if e != nil {
			return nil, e
		}
	}
	book = searchReference(book, existing)
	// With no linked book the reader chooses which files to browse.
	// A filter can narrow results only, never determine download rights.
	scope := str(b, "scope")
	if scope != "" && (key != "" || format != "book" || !among(scope, "books", "comics")) {
		return nil, invalid
	}
	q := limit(first(str(b, "q"), str(book, "title")), 160)
	if len([]rune(q)) < 2 && key == "" {
		return nil, invalid
	}
	scopeAccess := a.access(ctx, owner)
	if scopeAccess.requestOnly && (existing == nil || !canHandle(u, existing)) {
		return nil, forbidden
	}
	if existing != nil && !scopeAccess.matches(existing) {
		return nil, staleRoute
	}
	if !scopeAccess.active {
		return M{"rows": []M{}, "errors": []string{}, "unassigned": true}, nil
	}
	if !scopeAccess.allowSearch(owner) {
		return nil, slowDown
	}
	rules := obj(a.policy(owner)["rules"])
	if format == "book" && !anyPrintAllowed(rules) || format == "audio" && permission(rules, "audio") == "deny" || suggest && (key == "" || !scopeAccess.on("prowlarr")) {
		return nil, forbidden
	}
	settings := a.config("classification")
	if suggest && !yes(b["refresh"]) && key != "" && format == "book" && str(book, "seriesNumber") != "" {
		kind, reason := classify(book, M{}, settings, rules, "", "")
		probe := M{"user_id": owner, "book_id": key, "format": format, "category": kind, "classified_by": reason, "data": encoded(book), "language": lang}
		if found, err := a.packCandidates(ctx, probe); err == nil && len(found.choices) > 0 {
			return M{"pack": true, "rows": []M{}}, nil
		}
	}
	preferred := lang
	if preferred == "any" {
		preferred = first(str(rules, "language"), "fr")
	}
	rows, problems := scopeAccess.releases(ctx, book, q, format, lang, rules, suggest, manualSearchTerms(book, q, format))
	if suggest && len(problems) > 0 {
		return nil, fail{502, "Prowlarr ne répond pas. Vérifiez la connexion."}
	}
	candidates := []candidate{}
	allowDistant := showDistant(u, rules, scopeAccess.config("prowlarr"))
	var options []proposedOffer
	v := offerView{}
	if b["view"] == "cards" {
		v.lang = a.interfaceLanguage(ctx, u)
	}
	distantRows := []M{}
	diagnostics := map[string]int{}
	matchOffer := a.offerMatcher(ctx, book, format, rows...)
	for _, r := range rows {
		src := str(r, "source")
		if rules[src] == "deny" {
			continue
		}
		if scope != "" && illustratedRelease(r) != (scope == "comics") {
			diagnostics["format"]++
			continue
		}
		info, reason := matchOffer(r, q, preferred, allowDistant)
		if reason != "" {
			diagnostics[reason]++
			continue
		}
		if lang != "any" && info.row["language"] != lang {
			if str(info.row, "language") == "" {
				diagnostics["unknown"]++
			} else {
				diagnostics["language"]++
			}
			continue
		}
		available := src == "web" || scopeAccess.on(src)
		if _, e := scopeAccess.sourceOptions(r, true); e != nil {
			diagnostics["invalid"]++
			continue
		}
		kind := format
		if format == "book" {
			if existing != nil {
				kind, _ = transferKind(existing, r, rules, "")
			} else {
				kind, _ = classify(book, r, settings, rules, "", "")
			}
		}
		if permission(rules, kind) == "deny" {
			diagnostics["blocked"]++
			continue
		}
		info.row["category"] = kind
		if scopeAccess.manager > 0 && src != "torrent" {
			continue
		}
		if key != "" {
			info.row["comparison"] = v.comparison(book, r, format, info.row)
			info.row["reliable"] = info.strict
		}
		review := yes(info.row["review"])
		confirm := review && u.Admin != 1 && r["provider"] == "prowlarr" && rules["distantResults"] == "confirm" && key != ""
		direct := available && canLaunch(u, rules, kind) && (!review || u.Admin == 1 || confirm)
		distant := yes(info.row["distant"])
		if src == "torrent" {
			if selected, err := scopeAccess.sourceOptions(r, true); err == nil {
				r["clientKey"] = selected["clientKey"]
			}
		}
		t := ticket{request: id, user: u.ID, book: key, format: format, query: q, data: r, direct: direct, distant: distant, confirm: confirm && direct}
		if str(info.row, "volumeSource") != "" {
			t.volume = str(info.row, "detectedVolume")
		}
		for _, k := range []string{"name", "title", "author", "indexer"} {
			info.row[k] = limit(r[k], 360)
		}
		info.row = combine(info.row, M{"source": src, "size": number(r["size"]), "seeds": r["seeds"], "direct": direct, "enabled": available})
		annotateOffer(book, format, info.row)
		if review && existing != nil && canHandle(u, existing) {
			info.row["requireAck"] = true
		}
		options = append(options, proposedOffer{info, t})
	}
	for _, o := range distinctOffers(options) {
		info := o.candidate
		info.row["ticket"] = a.issue(o.ticket)
		if o.ticket.distant {
			diagnostics["edition"]++
			distantRows = append(distantRows, info.row)
		} else {
			candidates = append(candidates, info)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].score > candidates[j].score })
	out, others := []M{}, []M{}
	for _, c := range candidates {
		if yes(c.row["otherFormat"]) {
			others = append(others, c.row)
		} else {
			out = append(out, c.row)
		}
	}
	if b["view"] == "cards" {
		v = offerView{lang: v.lang, request: id, inline: key == "", suggest: suggest, admin: u.Admin == 1,
			approving: existing != nil && canHandle(u, existing), pending: existing["status"] == "pending"}
		return v.project(out, others, distantRows, diagnostics, problems, lang), nil
	}
	return M{"rows": out, "otherFormats": others, "distant": distantRows, "errors": problems, "language": lang, "excluded": diagnostics}, nil
}
func (a *App) selectOffer(ctx context.Context, u user, b M) (any, error) {
	scopeAccess := a.access(ctx, u.ID)
	if scopeAccess.requestOnly {
		return nil, forbidden
	}
	t, e := a.consume(str(b, "ticket"), u.ID, 0)
	if e != nil {
		return nil, e
	}
	r := t.data
	src := str(r, "source")
	rules := obj(a.policy(u.ID)["rules"])
	if rules[src] == "deny" || str(r, "provider") != "" && !scopeAccess.on(str(r, "provider")) {
		return nil, forbidden
	}
	book := M{}
	if t.book != "" {
		book, e = a.book(ctx, t.book)
		if e != nil {
			return nil, e
		}
	}
	lang := a.language(u.ID)
	if t.confirm && (rules["distantResults"] != "confirm" || !yes(b["acknowledge"])) {
		return nil, forbidden
	}
	if t.distant && (!showDistant(u, rules, scopeAccess.config("prowlarr")) || !yes(b["acknowledge"])) {
		return nil, forbidden
	}
	match, reason := a.matchTicket(ctx, book, t, lang)
	if needsReviewAck(match, t.direct) && !yes(b["acknowledge"]) {
		return nil, forbidden
	}
	if reason != "" || lang != "any" && match.row["language"] != lang {
		return nil, conflict("La sélection ne correspond plus à vos préférences.")
	}
	// The ticket is an upper bound. Recheck the resolved category and the
	// latest permissions inside the transaction that creates the request.
	direct := t.direct
	if yes(match.row["review"]) && !t.confirm && u.Admin != 1 {
		direct = false
	}
	opts, e := scopeAccess.sourceOptions(r, !direct)
	if e != nil {
		return nil, e
	}
	if t.distant {
		opts["distant"] = true
	}
	if t.confirm {
		opts["readerConfirmed"] = true
	}
	if t.book == "" {
		title, author := limit(b["title"], 300), limit(b["author"], 250)
		if title == "" || author == "" {
			return nil, bad("Indiquez le titre et l’auteur.")
		}
		book = M{"title": title, "author": author, "provider": "Fichiers à télécharger", "formats": []string{t.format}, "preferred": t.format, "language": match.row["language"]}
		book["id"] = "manual:" + digest(workKey(book))
		if m := obj(r["book"]); m["title"] == title && m["author"] == author {
			book = m
		}
		t.book = str(book, "id")
		if e = a.saveBooks(ctx, []M{book}); e != nil {
			return nil, e
		}
	}
	choice := &selection{data: opts, direct: direct}
	in := input{ID: t.book, Format: t.format, Note: str(b, "note"), Choice: choice, MailAddress: str(b, "mailAddress")}
	in.Category = str(b, "category")
	if v, present := b["mail"]; present {
		want, ok := v.(bool)
		if !ok {
			return nil, invalid
		}
		in.Mail = &want
	}
	e = a.changeBook(ctx, u, "requests", in)
	return M{"id": choice.id, "direct": choice.direct}, e
}
func (a *App) autoSelect(ctx context.Context, r M) {
	defer a.notify("refresh")
	defer a.wake()
	id := number(r["id"])
	format := str(r, "format")
	uid := number(r["user_id"])
	scopeAccess := a.access(ctx, uid)
	// A group manager may explicitly approve an automatic selection.
	key := str(decode(r["options"]), "delegatedGrant")
	delegated := key != ""
	selected := false
	if delegated {
		defer func() {
			if !selected && ctx.Err() == nil {
				a.returnToManager(ctx, r)
			}
		}()
		if !scopeAccess.autoReader() || scopeAccess.grant != key || !scopeAccess.matches(r) || !scopeAccess.allowSearch(uid) {
			return
		}
	}
	// A central request from a reader always needs the owner's own choice.
	if !delegated && (scopeAccess.requestOnly && scopeAccess.manager == 0 || !scopeAccess.matches(r) || !scopeAccess.allowSearch(uid)) {
		_ = a.exec(ctx, "UPDATE autoselect SET phase='review',label=? WHERE request_id=? AND phase='searching'", "En attente de prise en charge", id)
		return
	}
	if !delegated && a.tryPack(ctx, r) {
		return
	}
	book := searchReference(decode(r["data"]), r)
	if yes(book["provisional"]) {
		if delegated {
			return
		}
		_ = a.exec(ctx, "UPDATE autoselect SET phase='review',label=? WHERE request_id=? AND phase='searching'", "Titre du tome à vérifier avant de choisir un fichier.", id)
		return
	}
	lang := first(str(r, "language"), "any")
	rules := obj(a.policy(uid)["rules"])
	preferred := lang
	if preferred == "any" {
		preferred = first(str(rules, "language"), "fr")
	}
	if delegated && (rules["torrent"] == "deny" || permission(rules, requestKind(r)) == "deny") {
		return
	}
	title := str(book, "title")
	rows, problems := scopeAccess.releases(ctx, book, title, format, lang, rules, delegated, searchTerms(book, title, format))
	if delegated && len(problems) > 0 {
		return
	}
	best := -1
	var opts M
	for _, row := range rows {
		if row["provider"] == "prowlarr" {
			title, _, _ := identifiedTitle(book, format)
			extra := withoutPhrase(canonical(str(row, "title")), title)
			if releasePack(title, canonical(str(row, "title"))) || nonBook.MatchString(extra) {
				continue
			}
		}
		info, ok := assess(book, row, format, "", preferred)
		if !ok || !info.strict || !delegated && info.score <= best || lang != "any" && info.row["language"] != lang || rules[str(row, "source")] == "deny" || !scopeAccess.on(str(row, "provider")) {
			continue
		}
		if delegated && !reliableReaderFile(book, row, info, format, preferred) {
			continue
		}
		if number(row["size"]) > maxBytes() && among(str(row, "source"), "web", "webshare") {
			continue
		}
		o, e := scopeAccess.sourceOptions(row, false)
		if e != nil {
			continue
		}
		o["automatic"] = true
		o["provider"] = row["provider"]
		if delegated {
			if opts != nil {
				return
			}
			o["delegatedGrant"] = key
		} else if kind, _ := transferKind(r, o, rules, ""); permission(rules, kind) != "auto" {
			continue
		}
		best = info.score
		opts = o
	}
	if ctx.Err() != nil {
		return
	}
	reason := "Aucun fichier suffisamment fiable parmi les sources autorisées."
	if len(problems) > 0 {
		reason += " Services indisponibles · " + strings.Join(problems, ", ")
	}
	if best >= 0 {
		err := a.write(ctx, func(tx *sql.Tx) error {
			if err := allowTransfer(tx, r, opts, true); err != nil {
				return err
			}
			res, e := tx.Exec("UPDATE requests SET status='queued',source=?,options=?,updated=? WHERE id=? AND status='waiting' AND EXISTS(SELECT 1 FROM autoselect WHERE request_id=? AND phase='searching')", opts["source"], encoded(opts), now(), id, id)
			if e != nil {
				return e
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return conflict("Demande modifiée.")
			}
			_, e = tx.Exec("UPDATE autoselect SET phase='selected',label=? WHERE request_id=?", opts["chosenLabel"], id)
			return e
		})
		if err == nil {
			selected = true
			a.event(ctx, id, "queued")
			return
		}
		reason = safeError(err)
	}
	if !delegated {
		_ = a.exec(ctx, "UPDATE autoselect SET phase='review',label=? WHERE request_id=? AND phase='searching'", reason, id)
	}
}
