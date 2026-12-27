package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"image/jpeg"
	"net/http"
	"strings"
)

// Only accept a known portrait or a small square JPEG prepared on the device.
// Decode and encode again so EXIF, comments and trailing data never reach storage.
func prepareAvatar(choice *string, encoded string) (string, []byte, error) {
	if choice == nil || *choice != "photo" {
		if encoded != "" {
			return "", nil, invalid
		}
		if choice == nil {
			return "", nil, nil
		}
		if !among(*choice, "",
			"alice", "rabbit", "monte", "nemo", "elizabeth", "holmes", "ahab", "esmeralda", "dracula",
			"dorian", "prince", "scheherazade", "dartagnan", "bagheera", "anne", "mermaid", "quixote", "lupin") {
			return "", nil, invalid
		}
		return *choice, nil, nil
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(64<<10) {
		return "", nil, invalid
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) > 64<<10 {
		return "", nil, invalid
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 192 || cfg.Height != 192 {
		return "", nil, invalid
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", nil, invalid
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 88}); err != nil || out.Len() > 64<<10 {
		return "", nil, invalid
	}
	return "photo-" + random(), out.Bytes(), nil
}

// Check the same scope as the account list on every read. A cached URL alone
// must not keep granting access after reassignment or replacement.
func (a *App) serveAvatar(ctx context.Context, w http.ResponseWriter, u user, key string) error {
	if u.ID <= 0 || len(key) != 70 || !strings.HasPrefix(key, "photo-") {
		return missing
	}
	q := "SELECT photo FROM profile_avatars WHERE avatar=? AND photo IS NOT NULL"
	args := []any{key}
	if u.Role == "manager" {
		q += " AND (user_id=? OR user_id IN (SELECT u.id" + scopedReaders + "))"
		args = append(args, u.ID, u.ID)
	} else if u.Admin != 1 {
		q += " AND user_id=?"
		args = append(args, u.ID)
	}
	var data []byte
	err := a.db.QueryRowContext(ctx, q, args...).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return missing
	}
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	_, err = w.Write(data)
	return err
}
