package core

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var digits = regexp.MustCompile(`[0-9]+`)

func natural(s string) string {
	return digits.ReplaceAllStringFunc(strings.ToLower(s), func(v string) string { return fmt.Sprintf("%020d", number(v)) })
}
func incomingPath(c, r M, override string) string {
	clean := func(v string) string { return strings.TrimRight(strings.ReplaceAll(v, "\\", "/"), "/") }
	if override != "" {
		return clean(override)
	}
	p := clean(str(r, "client_path"))
	for _, prefix := range []string{clean(str(c, "prefix")), "/incoming"} {
		if prefix != "" && strings.HasPrefix(p, prefix+"/") {
			return strings.TrimPrefix(p, prefix+"/")
		}
	}
	return ""
}
func incomingRoot(config ...M) (*os.Root, error) {
	env := "INCOMING_DIR"
	if len(config) > 0 {
		env = first(str(config[0], "incomingEnv"), env)
	}
	if env == "disabled" {
		return nil, staleRoute
	}
	dir := os.Getenv(env)
	if dir == "" {
		return nil, bad("Dossier de réception non configuré. Définissez INCOMING_DIR ou montez le dossier des téléchargements terminés dans /incoming avec Docker.")
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, bad("Dossier de réception inaccessible. Vérifiez le partage et ses permissions de lecture.")
	}
	return root, nil
}

func incomingCheck(c M) string {
	message, _ := incomingFolderStatus(c)
	return message
}

func incomingFolderStatus(c M) (string, bool) {
	root, err := incomingRoot(c)
	if err != nil {
		return safeError(err), false
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return "Le dossier de réception ne peut pas être ouvert en lecture.", false
	}
	defer dir.Close()
	_, err = dir.Readdirnames(1)
	if err == io.EOF {
		return "Dossier de réception vide. Vérifiez que le dossier partagé est bien monté.", false
	}
	if err != nil {
		return "Le dossier de réception ne peut pas être lu.", false
	}
	if str(c, "prefix") == "" {
		return "Dossier de réception lisible. Précisez le chemin vu par le client torrent s’il diffère de /incoming.", true
	}
	return "Dossier de réception lisible. Vérifiez qu’il correspond au chemin indiqué dans le client torrent.", true
}

func checkClientPath(root *os.Root, c M, path string) string {
	rel := incomingPath(c, M{"client_path": path}, "")
	if !fs.ValidPath(rel) || rel == "." || strings.ContainsAny(rel, ":\\") {
		return "Le dernier téléchargement de Lectivane est hors du dossier indiqué. Vérifiez le chemin vu par le client torrent."
	}
	info, err := root.Lstat(filepath.FromSlash(rel))
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return "Le dernier téléchargement de Lectivane est introuvable dans le dossier partagé. Vérifiez le montage."
	}
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return "Le dernier téléchargement est présent mais inaccessible en lecture."
	}
	_ = f.Close()
	return "Le dernier téléchargement de Lectivane est accessible en lecture dans le dossier partagé."
}

func incoming(ctx context.Context, rel, format, tmp string, config ...M) (*os.File, error) {
	root, e := incomingRoot(config...)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	if !fs.ValidPath(rel) || rel == "." || strings.ContainsAny(rel, ":\\") {
		return nil, bad("Le chemin transmis ne correspond pas au dossier de réception. Vérifiez le dossier des téléchargements terminés dans Connexions ou indiquez le fichier relatif.")
	}
	path := ""
	for part := range strings.SplitSeq(rel, "/") {
		path = filepath.Join(path, part)
		info, e := root.Lstat(path)
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return nil, bad("Fichier inaccessible ou lien symbolique refusé.")
		}
	}
	file, e := root.Open(path)
	if e != nil {
		return nil, e
	}
	stat, e := file.Stat()
	if e != nil {
		_ = file.Close()
		return nil, e
	}
	if !stat.IsDir() {
		if !stat.Mode().IsRegular() || !compatible(format, extension(path)) || stat.Size() <= 0 || stat.Size() > maxBytes() {
			_ = file.Close()
			return nil, bad("Fichier incompatible ou trop volumineux.")
		}
		return file, nil
	}
	const maxEntries = 10000
	entries, e := file.ReadDir(maxEntries + 1)
	_ = file.Close()
	if e != nil && e != io.EOF {
		return nil, e
	}
	if len(entries) > maxEntries {
		return nil, bad("Dossier trop volumineux. Précisez le fichier à importer.")
	}
	files := []string{}
	for _, it := range entries {
		if it.Type().IsRegular() && compatible(format, extension(it.Name())) {
			files = append(files, filepath.Join(path, it.Name()))
		}
	}
	if len(files) == 1 {
		return incoming(ctx, filepath.ToSlash(files[0]), format, tmp, config...)
	}
	if len(files) < 2 || len(files) > 500 || format != "audio" {
		return nil, bad("Précisez un seul fichier ou un dossier de pistes MP3.")
	}
	sort.SliceStable(files, func(i, j int) bool { return natural(files[i]) < natural(files[j]) })
	return joinMP3(ctx, root, files, tmp)
}
func joinMP3(ctx context.Context, root *os.Root, files []string, tmp string) (*os.File, error) {
	result, e := os.OpenFile(filepath.Join(tmp, "prepared.mp3"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	var total int64
	for _, p := range files {
		info, e := root.Lstat(p)
		if e != nil || !info.Mode().IsRegular() || extension(p) != "mp3" || info.Size() <= 0 || info.Size() > maxBytes()-total {
			_ = result.Close()
			return nil, bad("Le dossier doit contenir seulement des pistes MP3 dans la limite de taille.")
		}
		total += info.Size()
		f, e := root.Open(p)
		if e != nil {
			_ = result.Close()
			return nil, e
		}
		c, cancel := context.WithTimeout(ctx, 180*time.Second)
		cmd := exec.CommandContext(c, first(os.Getenv("FFMPEG"), "ffmpeg"), "-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "pipe", "-f", "mp3", "-i", "pipe:0", "-map", "0:a:0", "-map_metadata", "-1", "-c:a", "copy", "-f", "mp3", "-write_xing", "0", "-id3v2_version", "0", "pipe:1")
		cmd.Stdin = f
		cmd.Stdout = result
		err := cmd.Run()
		cancel()
		_ = f.Close()
		if err != nil {
			_ = result.Close()
			return nil, bad("Assemblage audio impossible. Vérifiez FFmpeg et les pistes MP3.")
		}
	}
	if _, e = result.Seek(0, 0); e != nil {
		_ = result.Close()
		return nil, e
	}
	return result, nil
}
func extract(ctx context.Context, file *os.File, format, tmp string) (*os.File, error) {
	info, e := file.Stat()
	if e != nil {
		return nil, e
	}
	reader, e := zip.NewReader(file, info.Size())
	if e != nil || len(reader.File) > 2000 {
		return nil, bad("Archive ZIP illisible ou trop complexe.")
	}
	items := []*zip.File{}
	left := uint64(maxBytes())
	for _, f := range reader.File {
		if !fs.ValidPath(strings.TrimSuffix(f.Name, "/")) || strings.ContainsAny(f.Name, "\\:") || f.Mode()&os.ModeSymlink != 0 {
			return nil, bad("Chemin ou lien interdit dans l’archive.")
		}
		ext := extension(f.Name)
		if f.FileInfo().IsDir() || !compatible(format, ext) || ext == "zip" || strings.HasPrefix(f.Name, "__MACOSX/") {
			continue
		}
		if !f.Mode().IsRegular() || f.UncompressedSize64 == 0 || f.UncompressedSize64 > left {
			return nil, bad("Taille de l’archive incorrecte.")
		}
		left -= f.UncompressedSize64
		items = append(items, f)
	}
	if len(items) == 0 || len(items) > 500 || format == "book" && len(items) > 1 {
		return nil, bad("L’archive doit contenir un livre ou des pistes MP3.")
	}
	sort.SliceStable(items, func(i, j int) bool { return natural(items[i].Name) < natural(items[j].Name) })
	files := []string{}
	for i, item := range items {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		name := fmt.Sprintf("%05d.%s", i, extension(item.Name))
		in, err := item.Open()
		if err != nil {
			return nil, err
		}
		f, err := os.OpenFile(filepath.Join(tmp, name), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			_ = in.Close()
			return nil, err
		}
		n, e := io.Copy(f, io.LimitReader(in, int64(item.UncompressedSize64)+1))
		readErr := in.Close()
		writeErr := f.Close()
		if e != nil || readErr != nil || writeErr != nil || n != int64(item.UncompressedSize64) {
			return nil, bad("Archive incomplète ou corrompue.")
		}
		files = append(files, name)
	}
	if len(files) == 1 {
		return os.Open(filepath.Join(tmp, files[0]))
	}
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return joinMP3(ctx, root, files, tmp)
}
func (a *App) prepared(ctx context.Context, r, j M, tmp string) (*os.File, error) {
	var f *os.File
	var err error
	format := str(r, "format")
	if str(r, "filename") != "" {
		f, err = a.verified(ctx, r)
	} else if str(r, "source") == "torrent" && str(j, "file_override") == "" {
		f, err = a.prepareTorrent(ctx, r, tmp)
	} else {
		if number(r["responsible"]) != 0 {
			return nil, forbidden
		}
		path := incomingPath(a.config(str(r, "source")), r, str(j, "file_override"))
		f, err = incoming(ctx, path, format, tmp)
	}
	if err != nil {
		return nil, err
	}
	if extension(f.Name()) == "zip" {
		defer f.Close()
		if err := checkTorrentPayload(r, "zip"); err != nil {
			return nil, err
		}
		f, err = extract(ctx, f, format, tmp)
		if err != nil {
			return nil, err
		}
	}
	var header [512]byte
	n, err := f.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		_ = f.Close()
		return nil, err
	}
	if e := validateFile(extension(f.Name()), header[:n]); e != nil {
		_ = f.Close()
		return nil, e
	}
	if str(r, "filename") == "" {
		if e := checkTorrentFile(r, f); e != nil {
			_ = f.Close()
			return nil, e
		}
	}
	return f, nil
}
