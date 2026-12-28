package core

import (
	"slices"
	"strings"
)

// Amazon's Send to Kindle email limit is 50 MB. The configured SMTP
// attachment limit (MiB) also applies and may be lower.
const kindleLimit int64 = 50000000

var kindleFormats = []string{"epub", "pdf", "txt"}

// The browser can preview a file before its size is known. Project only
// the limits for this recipient, never the SMTP or link configuration.
func mailCapabilities(recipient M, linkBase string) {
	if allowMailLink(M{"address": recipient["address"], "device": recipient["device"], "linkBase": linkBase}) {
		recipient["mailLink"] = true
	}
	if kindleAddress(str(recipient, "device")) {
		recipient["devicePolicy"] = M{"formats": kindleFormats, "maxBytes": kindleLimit}
	}
}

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
	if !slices.Contains(kindleFormats, ext) {
		return bad("Ce format ne peut pas être envoyé à Kindle. Choisissez un EPUB, PDF ou TXT.")
	}
	if size > kindleLimit {
		return bad("Ce fichier dépasse la limite de 50 Mo pour l’envoi à Kindle.")
	}
	return nil
}
