package core

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
)

type profile struct {
	InterfaceLanguage *string `json:"interfaceLanguage"`
	Display           string  `json:"displayName"`
	Color             string  `json:"color"`
	Avatar            string  `json:"avatar,omitempty"`
	Theme             string  `json:"theme"`
	Format            string  `json:"format"`
	Seen              int64   `json:"seen"`
	Rename            bool    `json:"canRename"`
}

func (a *App) canRename(u user) bool {
	return a.cfg.Proxy == "" && !u.Proxy && u.Library == "" && u.OIDC == 0 && (u.Managed == nil || *u.Managed == 0)
}

// Verify the password before taking the write lock. Recheck the session and
// credentials in the same transaction that commits the profile changes.
func (a *App) prepareRename(ctx context.Context, u user, t, name, current string) (func(*sql.Tx) error, error) {
	if !a.canRename(u) {
		return nil, fail{403, "Le nom de connexion est géré par votre fournisseur d’identité."}
	}
	name = strings.TrimSpace(name)
	if !accountPattern.MatchString(name) {
		return nil, fail{400, "Choisissez un identifiant de 2 à 50 caractères."}
	}
	var stored string
	if err := a.db.QueryRowContext(ctx, "SELECT password FROM users WHERE id=?", u.ID).Scan(&stored); err != nil {
		return nil, err
	}
	if !verify(current, stored) {
		return nil, fail{403, "Mot de passe actuel incorrect."}
	}
	return func(tx *sql.Tx) error {
		if name == u.Name {
			return nil
		}
		var taken bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE name=?1 AND id<>?2)
			OR EXISTS(SELECT 1 FROM library_accounts WHERE login_name=?1 COLLATE NOCASE AND user_id<>?2)`, name, u.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fail{409, "Cet identifiant existe déjà."}
		}
		res, err := tx.Exec(`UPDATE users SET name=? WHERE id=? AND name=? AND password=? AND enabled=1
			AND EXISTS(SELECT 1 FROM sessions WHERE token=? AND user_id=? AND expires>?)`, name, u.ID, u.Name, stored, t, u.ID, now())
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return forbidden
		}
		if deployment := strings.TrimSpace(a.cfg.Owner); u.ID == a.ownerID.Load() && deployment != "" {
			if _, err := tx.Exec("UPDATE instance_owner SET deployment_name=? WHERE user_id=?", deployment, u.ID); err != nil {
				return err
			}
		}
		_, err = tx.Exec("DELETE FROM sessions WHERE user_id=? AND token<>?", u.ID, t)
		return err
	}, nil
}

func (a *App) preferences(ctx context.Context, u user) (profile, error) {
	p := profile{Color: "sunset", Theme: "device", Format: "all", Rename: a.canRename(u)}
	err := a.db.QueryRowContext(ctx, `SELECT display_name,color,theme,format,seen,ui_language,coalesce(avatar,'')
		FROM profiles LEFT JOIN profile_avatars USING(user_id) WHERE user_id=?`, u.ID).Scan(&p.Display, &p.Color, &p.Theme, &p.Format, &p.Seen, &p.InterfaceLanguage, &p.Avatar)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err == nil && p.Format != "all" && permission(obj(a.policy(u.ID)["rules"]), p.Format) == "deny" {
		p.Format = "all"
	}
	return p, err
}
func (a *App) saveProfile(ctx context.Context, u user, t string, in input, op string) error {
	if op == "activity/read" {
		if in.Seen <= 0 || in.Seen > time.Now().UnixMilli() {
			return invalid
		}
		_, err := a.writer.ExecContext(ctx, "INSERT INTO profiles(user_id,seen) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET seen=max(seen,excluded.seen)", u.ID, in.Seen)
		return err
	}
	if op == "theme" {
		if !slices.Contains([]string{"device", "light", "dark"}, in.Theme) {
			return invalid
		}
		_, err := a.writer.ExecContext(ctx, "INSERT INTO profiles(user_id,theme) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET theme=excluded.theme", u.ID, in.Theme)
		return err
	}
	var rename func(*sql.Tx) error
	if op == "rename" || op == "profile" && in.UseDisplayForLogin {
		name := in.Name
		if op == "profile" {
			name = in.Display
		}
		var err error
		rename, err = a.prepareRename(ctx, u, t, name, in.Current)
		if err != nil {
			return err
		}
		if op == "rename" {
			return a.write(ctx, rename)
		}
	}
	display := strings.TrimSpace(in.Display)
	if in.InterfaceLanguage != nil && *in.InterfaceLanguage != "" && !validInterfaceLanguage(*in.InterfaceLanguage) {
		return invalid
	}
	if len([]rune(display)) > 48 || strings.IndexFunc(display, unicode.IsControl) >= 0 ||
		!slices.Contains([]string{"sunset", "ocean", "forest", "violet", "berry"}, in.Color) ||
		!slices.Contains([]string{"device", "light", "dark"}, in.Theme) ||
		!slices.Contains([]string{"all", "book", "audio", "manga", "bd"}, in.Format) ||
		!slices.Contains([]string{"any", "fr", "en", "es", "pt", "it", "nl", "de"}, in.Language) {
		return invalid
	}
	key, photo, err := prepareAvatar(in.AvatarChoice, in.Photo)
	if err != nil {
		return err
	}
	return a.write(ctx, func(tx *sql.Tx) error {
		if rename != nil {
			if err := rename(tx); err != nil {
				return err
			}
		}
		if in.Format != "all" {
			var rules string
			if err := tx.QueryRow("SELECT coalesce((SELECT rules FROM policies WHERE user_id=?),'{}')", u.ID).Scan(&rules); err != nil {
				return err
			}
			if permission(decode(rules), in.Format) == "deny" {
				return fail{403, "Ce format n’est plus autorisé pour votre compte. Choisissez un autre format."}
			}
		}
		if _, err := tx.Exec(`INSERT INTO profiles(user_id,display_name,color,theme,format,ui_language) VALUES(?,?,?,?,?,coalesce(?,''))
  ON CONFLICT(user_id) DO UPDATE SET display_name=excluded.display_name,color=excluded.color,theme=excluded.theme,format=excluded.format,ui_language=coalesce(?,profiles.ui_language)`, u.ID, display, in.Color, in.Theme, in.Format, in.InterfaceLanguage, in.InterfaceLanguage); err != nil {
			return err
		}
		if in.AvatarChoice != nil {
			if key == "" {
				_, err = tx.Exec("DELETE FROM profile_avatars WHERE user_id=?", u.ID)
			} else {
				_, err = tx.Exec(`INSERT INTO profile_avatars(user_id,avatar,photo) VALUES(?,?,?)
					ON CONFLICT(user_id) DO UPDATE SET avatar=excluded.avatar,photo=excluded.photo`, u.ID, key, photo)
			}
			if err != nil {
				return err
			}
		}
		if in.Address != nil {
			if err := setRecipient(tx, u.ID, *in.Address, in.Device, in.Automatic); err != nil {
				return err
			}
		}
		_, err := tx.Exec("INSERT OR REPLACE INTO reading_languages VALUES(?,?)", u.ID, in.Language)
		return err
	})
}
