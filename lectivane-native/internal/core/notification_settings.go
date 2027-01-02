package core

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"slices"
	"strings"
)

// The same event identifiers feed the editor, validation, queue and transports.
// A blank reader label excludes that event from the simplified view.
type noticeEvent struct {
	key, label, reader string
	tab, role          string // Community confirmations can be restricted to one role.
}

var noticeEvents = []noticeEvent{
	{key: "pending", label: "Demande reçue"},
	{key: "waiting", label: "Approbation", reader: "Demande approuvée"},
	{key: "rejected", label: "Refus", reader: "Demande refusée"},
	{key: "queued", label: "Mise en file"},
	{key: "cancelled", label: "Annulation"},
	{key: "done", label: "Téléchargement terminé", reader: "Téléchargement terminé"},
	{key: "failed", label: "Échec du transfert", reader: "Échec du transfert"},
	{key: "imported", label: "Import traité"},
	{key: "import_failed", label: "Échec de l’import"},
	{key: "mailed", label: "Livre envoyé par e-mail"},
	{key: "mail_failed", label: "Échec de l’envoi du livre"},
	{key: "library_proposed", label: "Ajout d’une bibliothèque", tab: "all", role: "owner"},
	{key: "plex_proposed", label: "Ajout d’un serveur Plex", tab: "identities", role: "owner"},
	{key: "services_proposed", label: "Activation de services de téléchargement", tab: "resources", role: "owner"},
	{key: "reader_proposed", label: "Prise en charge d’un lecteur", tab: "resources", role: "manager"},
	{key: "transfer_proposed", label: "Transfert d’une bibliothèque", tab: "all"},
	{key: "plex_requested", label: "Accès d’un lecteur via Plex", tab: "identities"},
	{key: "file_requested", label: "Accès à un fichier", tab: "deliveries"},
}

func noticeByKey(key string) noticeEvent {
	for _, e := range noticeEvents {
		if e.key == key {
			return e
		}
	}
	return noticeEvent{}
}

func (e noticeEvent) available(u user, admin bool) bool {
	return e.title(admin) != "" && (e.tab == "" || (among(u.Role, "owner", "manager") && (e.role == "" || e.role == u.Role)))
}

func (e noticeEvent) title(admin bool) string {
	if admin {
		return e.label
	}
	return e.reader
}

type noticeChannel struct {
	id, label string
	private   bool // requires an administrator's own integration
	send      func(context.Context, *App, M, M) error
}

var noticeChannels = []noticeChannel{
	{"email", "E-mail", false, sendNoticeMail},
	{"webhook", "Webhook", true, sendNoticeHook},
}

func (a *App) noticeAdmin(u user) bool {
	return a.canManageInstance(u) || u.Role == "manager" && a.ownerID.Load() > 0
}

func (a *App) noticeOwner(u user, ch noticeChannel) int64 {
	if ch.id == "webhook" && a.canManageInstance(u) {
		return 0
	}
	return u.ID
}

func noticeDestination(value string, delegated bool) error {
	url, err := webURL(value)
	if err != nil {
		return err
	}
	if len(value) > 2048 {
		return invalid
	}
	if delegated {
		ip, err := netip.ParseAddr(url.Hostname())
		if url.Scheme != "https" || url.Port() != "" && url.Port() != "443" || !strings.Contains(url.Hostname(), ".") || err == nil && !publicIP(ip) {
			return bad("Utilisez une adresse HTTPS publique pour votre webhook.")
		}
	}
	return nil
}

func noticeWebhook(input, old M, delegated bool) (M, error) {
	url := first(strings.TrimSpace(str(input, "url")), str(old, "url"))
	token := str(input, "token")
	if url != "" {
		if err := noticeDestination(url, delegated); err != nil {
			return nil, err
		}
	}
	if token == "" && url == str(old, "url") && !yes(input["clearToken"]) {
		token = str(old, "token")
	}
	if len(token) > 4096 || strings.ContainsAny(token, "\r\n") {
		return nil, invalid
	}
	if yes(input["enabled"]) && url == "" {
		return nil, bad("Indiquez l’URL du webhook.")
	}
	return M{"url": url, "token": token}, nil
}

func (a *App) configureNotifications(ctx context.Context, u user, b M) error {
	if u.ID <= 0 {
		return forbidden
	}
	admin := a.noticeAdmin(u)
	return a.write(ctx, func(tx *sql.Tx) error {
		var role int
		if err := tx.QueryRow("SELECT admin FROM users WHERE id=? AND enabled=1", u.ID).Scan(&role); err != nil || role != u.Admin || (u.Role == "manager") != managerActive(tx, u.ID) {
			return forbidden
		}
		processed := 0
		for _, ch := range noticeChannels {
			data, ok := b[ch.id].(M)
			if !ok {
				continue
			}
			if ch.private && !admin {
				return forbidden
			}
			uid := a.noticeOwner(u, ch)
			var before string
			err := tx.QueryRow("SELECT config FROM notification_routes WHERE user_id=? AND channel=?", uid, ch.id).Scan(&before)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			old := decode(before)
			events := []string{}
			keys := stringsOf(data["events"])
			for _, e := range noticeEvents {
				if slices.Contains(keys, e.key) {
					if !e.available(u, admin) {
						return forbidden
					}
					events = append(events, e.key)
				}
			}
			if len(events) != len(keys) {
				return invalid
			}
			var cfg M
			switch ch.id {
			case "email":
				var address string
				var smtp bool
				if err := tx.QueryRow(`SELECT coalesce((SELECT address FROM recipients WHERE user_id=?),''),
       coalesce((SELECT json_extract(config,'$.enabled') FROM services WHERE id='smtp'),0)`, u.ID).Scan(&address, &smtp); err != nil {
					return err
				}
				// A temporary SMTP outage must not prevent editing a separate webhook.
				unchanged := sameNoticeChannel(old, M{"events": events, "enabled": yes(data["enabled"])})
				if yes(data["enabled"]) && (smtp || !unchanged) {
					if !smtp || !email(address) {
						return bad("Vérifiez le serveur SMTP et votre adresse personnelle.")
					}
					if str(data, "recipient") != recipientRef(u.ID, "alerts", address) {
						return conflict("L’adresse de votre profil a changé. Rouvrez les notifications.")
					}
				}
				if pause, ok := data["pauseWatches"].(bool); ok {
					if pause {
						_, err = tx.Exec("INSERT OR IGNORE INTO notification_watch_pauses VALUES(?)", u.ID)
					} else {
						_, err = tx.Exec("DELETE FROM notification_watch_pauses WHERE user_id=?", u.ID)
					}
					if err != nil {
						return err
					}
				}
				cfg = M{}
			case "webhook":
				cfg, err = noticeWebhook(data, old, uid != 0)
				if err != nil {
					return err
				}
			default:
				return invalid
			}
			if yes(data["enabled"]) && len(events) == 0 {
				return bad("Sélectionnez au moins un événement par canal activé.")
			}
			cfg["events"], cfg["enabled"] = events, yes(data["enabled"])
			processed++
			// Earlier versions included checkbox names in the event list.
			// Ignore their order and the UI-only keys when preserving queued work.
			if before != "" && sameNoticeChannel(old, cfg) || before == "" && ch.id == "email" && len(events) == 0 {
				continue
			}
			if uid == 0 {
				// Preserve the legacy API and pending deliveries when only mail settings change.
				if _, err = tx.Exec("DELETE FROM outbox WHERE route=0"); err != nil {
					return err
				}
				_, err = tx.Exec("INSERT OR REPLACE INTO services(id,config) VALUES('webhook',?)", encoded(cfg))
			} else {
				// A replacement gets a new immutable route. A retry can never use a new endpoint.
				if _, err = tx.Exec("DELETE FROM notification_channels WHERE user_id=? AND channel=?", uid, ch.id); err != nil {
					return err
				}
				_, err = tx.Exec("INSERT INTO notification_channels(user_id,channel,config) VALUES(?,?,?)", uid, ch.id, encoded(cfg))
			}
			if err != nil {
				return err
			}
		}
		if processed == 0 || processed != len(b) {
			return invalid
		}
		return nil
	})
}

func sameNoticeChannel(old, next M) bool {
	if yes(old["enabled"]) != yes(next["enabled"]) || str(old, "url") != str(next, "url") || str(old, "token") != str(next, "token") {
		return false
	}
	a, b := stringsOf(old["events"]), stringsOf(next["events"])
	for _, e := range noticeEvents {
		if slices.Contains(a, e.key) != slices.Contains(b, e.key) {
			return false
		}
	}
	return true
}
