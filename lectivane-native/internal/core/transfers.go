package core

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

func compatible(format, ext string) bool {
	if format == "book" {
		return among(ext, "epub", "pdf", "mobi", "azw3", "fb2", "txt", "cbz", "cbr", "zip")
	}
	return format == "audio" && among(ext, "m4a", "m4b", "mp3", "flac", "ogg", "opus", "wav", "zip")
}
func extension(s string) string { return strings.ToLower(strings.TrimPrefix(filepath.Ext(s), ".")) }
func maxBytes() int64 {
	n := number(os.Getenv("MAX_FILE_MB"))
	if n <= 0 || n > 1048576 {
		n = 4096
	}
	return n << 20
}

var unsafeName = regexp.MustCompile(`[\\/:*?"<>|\p{Cc}]`)

func fileStem(name string) string {
	name = strings.Trim(strings.Join(strings.Fields(unsafeName.ReplaceAllString(name, " ")), " "), " .")
	for len(name) > 190 {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	return first(name, "Livre")
}
func publicIP(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() {
		return false
	}
	if addr.Is6() {
		return netip.MustParsePrefix("2000::/3").Contains(addr) && !netip.MustParsePrefix("2000::/14").Contains(addr)
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "198.18.0.0/15", "224.0.0.0/3"} {
		if netip.MustParsePrefix(cidr).Contains(addr) {
			return false
		}
	}
	return true
}

// Resolve, validate and dial the same address for every new connection.
func webDial(ctx context.Context, network, target string) (net.Conn, error) {
	host, _, e := net.SplitHostPort(target)
	if e != nil {
		return nil, e
	}
	local := false
	for v := range strings.SplitSeq(os.Getenv("WEB_HOSTS"), ",") {
		if strings.EqualFold(host, strings.TrimSpace(v)) {
			local = true
		}
	}
	return dialWebAddress(ctx, network, target, local)
}

func dialWebAddress(ctx context.Context, network, target string, local bool) (net.Conn, error) {
	host, port, e := net.SplitHostPort(target)
	if e != nil {
		return nil, e
	}
	addresses, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if e != nil {
		return nil, e
	}
	dial := net.Dialer{Timeout: 12 * time.Second}
	for _, addr := range addresses {
		if !local && !publicIP(addr) {
			continue
		}
		conn, err := dial.DialContext(ctx, network, net.JoinHostPort(addr.String(), port))
		if err == nil {
			return conn, nil
		}
		e = err
	}
	if e != nil {
		return nil, e
	}
	return nil, bad("Hôte privé bloqué. Déclarez le serveur de confiance dans WEB_HOSTS.")
}

type stream struct {
	io.ReadCloser
	size int64
	ext  string
	dcc  net.Conn
}

func downloadStream(ctx context.Context, uri string) (stream, error) {
	transport := &http.Transport{DialContext: webDial, DisableKeepAlives: true, DisableCompression: true, TLSHandshakeTimeout: 12 * time.Second, ResponseHeaderTimeout: 45 * time.Second}
	cl := &http.Client{Transport: transport, CheckRedirect: func(r *http.Request, prev []*http.Request) error {
		if len(prev) > 6 {
			return bad("Trop de redirections.")
		}
		_, e := webURL(r.URL.String())
		return e
	}}
	res, e := httpRequest(ctx, cl, "GET", uri, headers{"Accept-Encoding": "identity"}, nil)
	if e != nil {
		return stream{}, bad("Source Web inaccessible. Pour un serveur privé vérifiez WEB_HOSTS.")
	}
	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	_, p, _ := mime.ParseMediaType(res.Header.Get("Content-Disposition"))
	types := map[string]string{"application/epub+zip": "epub", "application/pdf": "pdf", "audio/mpeg": "mp3", "audio/mp4": "m4b", "application/zip": "zip", "audio/flac": "flac", "audio/ogg": "ogg", "text/plain": "txt"}
	ext := first(extension(p["filename"]), types[typ], extension(res.Request.URL.Path))
	return stream{ReadCloser: res.Body, size: max(0, res.ContentLength), ext: ext}, nil
}

var dccOffer = regexp.MustCompile(`(?i)\x01DCC SEND ("[^"]+"|\S+) (\d+) (\d+) (\d+)\x01`)

func acceptDCC(ctx context.Context, line, bot string) (stream, error) {
	who, _, _ := strings.Cut(strings.TrimPrefix(line, ":"), "!")
	parts := dccOffer.FindStringSubmatch(line)
	if len(parts) == 0 || !strings.EqualFold(who, bot) {
		return stream{}, invalid
	}
	raw, port, size := number(parts[2]), number(parts[3]), number(parts[4])
	var ip [4]byte
	binary.BigEndian.PutUint32(ip[:], uint32(raw))
	addr := netip.AddrFrom4(ip)
	if raw > 4294967295 || !publicIP(addr) || port < 1024 || port > 65535 || size <= 0 || size > maxBytes() {
		return stream{}, bad("Offre DCC invalide.")
	}
	dial := net.Dialer{Timeout: 15 * time.Second}
	conn, err := dial.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), text(port)))
	if err != nil {
		return stream{}, err
	}
	return stream{ReadCloser: conn, size: size, ext: extension(strings.Trim(parts[1], "\"")), dcc: conn}, nil
}
func xdcc(ctx context.Context, c, o M) (stream, error) {
	dial := tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: &tls.Config{MinVersion: tls.VersionTLS12}}
	conn, e := dial.DialContext(ctx, "tcp", net.JoinHostPort(str(c, "host"), first(str(c, "port"), "6697")))
	if e != nil {
		return stream{}, e
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Minute))
	nick := "lv" + random()[:7]
	bot := str(c, "bot")
	if _, err := fmt.Fprintf(conn, "NICK %s\r\nUSER %s 0 * :Lectivane\r\n", nick, nick); err != nil {
		return stream{}, err
	}
	scanner := bufio.NewScanner(conn)
	sent := false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "PING ") {
			if _, err := fmt.Fprintf(conn, "PONG %s\r\n", line[5:]); err != nil {
				return stream{}, err
			}
			continue
		}
		if strings.Contains(line, " 001 "+nick+" ") {
			if _, err := fmt.Fprintf(conn, "JOIN %s\r\n", c["channel"]); err != nil {
				return stream{}, err
			}
		}
		if !sent && strings.Contains(line, " 366 "+nick+" ") {
			if _, err := fmt.Fprintf(conn, "PRIVMSG %s :XDCC SEND #%s\r\n", bot, o["pack"]); err != nil {
				return stream{}, err
			}
			sent = true
		}
		if sent && strings.HasPrefix(strings.ToLower(line), ":"+strings.ToLower(bot)+"!") && dccOffer.MatchString(line) {
			return acceptDCC(ctx, line, bot)
		}
	}
	if err := scanner.Err(); err != nil {
		return stream{}, err
	}
	return stream{}, bad("Aucune offre XDCC reçue.")
}
func validateFile(ext string, b []byte) error {
	h := strings.ToLower(strings.TrimSpace(string(b)))
	if len(b) == 0 || strings.HasPrefix(h, "<html") || strings.HasPrefix(h, "<!doctype html") {
		return bad("La source a renvoyé un document vide ou une page HTML.")
	}
	if among(ext, "epub", "zip", "cbz") && !strings.HasPrefix(string(b), "PK") {
		return bad("Archive non reconnue.")
	}
	if ext == "pdf" && !strings.HasPrefix(string(b), "%PDF-") {
		return bad("Document PDF non reconnu.")
	}
	return nil
}
func (a *App) receive(ctx context.Context, r, o, c M) (transfer, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
	defer cancel()
	var src stream
	var e error
	if o["source"] == "irc" {
		src, e = xdcc(ctx, c, o)
	} else {
		uri := str(o, "url")
		if o["source"] == "webshare" {
			w, err := a.webshare(ctx, c, "file_link", url.Values{"ident": {str(o, "ident")}})
			if err != nil {
				return transfer{}, err
			}
			uri = w.Link
		}
		src, e = downloadStream(ctx, uri)
	}
	if e != nil {
		return transfer{}, e
	}
	defer src.Close()
	stop := context.AfterFunc(ctx, func() { _ = src.Close() })
	defer stop()
	ext := first(str(o, "ext"), extension(str(o, "name")), src.ext)
	if !compatible(str(r, "format"), ext) {
		return transfer{}, bad("Extension incompatible avec le format demandé.")
	}
	if src.size > maxBytes() {
		return transfer{}, bad("Fichier trop volumineux.")
	}
	tmp, e := os.CreateTemp(a.cfg.Downloads, ".lectivane-*.part")
	if e != nil {
		return transfer{}, e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	sum := sha256.New()
	out := io.MultiWriter(tmp, sum)
	buf := make([]byte, 128<<10)
	var total, last int64
	for {
		if src.dcc != nil {
			_ = src.dcc.SetDeadline(time.Now().Add(time.Minute))
		}
		n, err := src.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxBytes() || src.size > 0 && total > src.size {
				return transfer{}, bad("Taille de transfert dépassée.")
			}
			if _, e = out.Write(buf[:n]); e != nil {
				return transfer{}, e
			}
			if src.dcc != nil {
				var ack [4]byte
				binary.BigEndian.PutUint32(ack[:], uint32(total))
				if _, e = src.dcc.Write(ack[:]); e != nil {
					return transfer{}, e
				}
			}
			if now()-last > 500 {
				last = now()
				var p int64
				if src.size > 0 {
					p = min(99, total*100/src.size)
				}
				_ = a.exec(ctx, "UPDATE requests SET progress=?,bytes=?,updated=? WHERE id=? AND status='running'", p, total, last, r["id"])
				a.notify("activity")
			}
		}
		if err == io.EOF || src.dcc != nil && src.size == total {
			break
		}
		if err != nil {
			return transfer{}, err
		}
	}
	if src.size > 0 && total != src.size {
		return transfer{}, bad("Transfert incomplet.")
	}
	return a.publishLocal(ctx, r, tmp, ext, total, hex.EncodeToString(sum.Sum(nil)))
}

func (a *App) publishLocal(ctx context.Context, r M, tmp *os.File, ext string, total int64, checksum string) (transfer, error) {
	var buf [512]byte
	n, _ := tmp.ReadAt(buf[:], 0)
	if e := validateFile(ext, buf[:n]); e != nil {
		return transfer{}, e
	}
	if e := tmp.Sync(); e != nil {
		return transfer{}, e
	}
	if e := tmp.Close(); e != nil {
		return transfer{}, e
	}
	b := decode(r["data"])
	name := fileStem(str(b, "author")+" - "+str(b, "title")) + " [" + str(r, "id") + "-" + random()[:8] + "]." + ext
	if ctx.Err() != nil {
		return transfer{}, ctx.Err()
	}
	if e := os.Rename(tmp.Name(), filepath.Join(a.cfg.Downloads, name)); e != nil {
		return transfer{}, e
	}
	return transfer{filename: name, checksum: checksum, bytes: total}, nil
}
func (a *App) verified(ctx context.Context, r M) (*os.File, error) {
	name := str(r, "filename")
	if name == "" || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return nil, missing
	}
	root, e := os.OpenRoot(a.cfg.Downloads)
	if e != nil {
		return nil, missing
	}
	defer root.Close()
	f, e := root.Open(name)
	if e != nil {
		return nil, missing
	}
	digest := sha256.New()
	var want string
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != number(r["bytes"]) || a.db.QueryRowContext(ctx, "SELECT digest FROM checksums WHERE request_id=?", r["id"]).Scan(&want) != nil {
		_ = f.Close()
		return nil, missing
	}
	if _, err = io.Copy(digest, f); err != nil || hex.EncodeToString(digest.Sum(nil)) != want {
		_ = f.Close()
		return nil, conflict("Fichier modifié depuis son téléchargement.")
	}
	if _, err = f.Seek(0, 0); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}
func (a *App) serveDownload(w http.ResponseWriter, r *http.Request, u user, id int64) error {
	row, e := a.requestRow(r.Context(), id)
	if e != nil || row["status"] != "done" || u.Admin != 1 && u.ID != number(row["user_id"]) {
		return missing
	}
	if u.Admin != 1 && (requestKind(row) == "review" || permission(obj(a.policy(u.ID)["rules"]), requestKind(row)) == "deny") {
		return forbidden
	}
	f, e := a.verified(r.Context(), row)
	if e != nil {
		return e
	}
	defer f.Close()
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": str(row, "filename")}))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, str(row, "filename"), time.UnixMilli(number(row["updated"])), f)
	return nil
}
