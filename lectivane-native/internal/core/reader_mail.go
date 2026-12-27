package core

import "strings"

// Amazon's Send to Kindle email limit is 50 MB. The configured SMTP
// attachment limit (MiB) also applies and may be lower.
const kindleLimit int64 = 50000000

func kindleAddress(address string) bool {
	_, host, _ := strings.Cut(strings.ToLower(address), "@")
	return host == "kindle.com" || strings.HasSuffix(host, ".kindle.com") || host == "kindle.cn"
}

func checkDevice(address, ext string, size int64) error {
	if !email(address) || !compatible("book", ext) {
		return bad("Vérifiez le format et l’adresse de votre liseuse.")
	}
	if !kindleAddress(address) {
		return nil
	}
	if !among(ext, "epub", "pdf", "txt") {
		return bad("Ce format ne peut pas être envoyé à Kindle. Choisissez un EPUB, PDF ou TXT.")
	}
	if size > kindleLimit {
		return bad("Ce fichier dépasse la limite de 50 Mo pour l’envoi à Kindle.")
	}
	return nil
}
