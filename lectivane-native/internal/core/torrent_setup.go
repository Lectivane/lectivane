package core

import (
	"context"
	_ "embed"
	"html/template"
	"os"
	"strings"
)

//go:embed torrent_setup.html
var torrentSetupHTML string

var torrentSetupFields = template.Must(template.New("torrent").Funcs(template.FuncMap{"tr": interfaceText}).Parse(torrentSetupHTML))

// Never pass a service config or credentials to a template. The only hint
// needed for a password or a token is whether a value has already been saved.
type torrentSetupView struct {
	Lang, Client, Auth, Retrieval        string
	URL, Username, Category, Tag, Prefix string
	HasPassword, HasToken, Incoming      bool
}

func torrentFields(lang, client string, c M, incoming bool) (string, error) {
	v := torrentSetupView{
		Lang: lang, Client: client, Auth: str(c, "auth"), Retrieval: first(str(c, "retrieval"), "auto"),
		URL: str(c, "url"), Username: str(c, "username"), Category: str(c, "category"), Tag: torrentLabel(c), Prefix: str(c, "prefix"),
		HasPassword: str(c, "password") != "", HasToken: str(c, "token") != "", Incoming: incoming,
	}
	if v.Auth == "" {
		switch {
		case v.Username != "":
			v.Auth = "password"
		case v.URL != "":
			v.Auth = "none"
		case client == "transmission":
			v.Auth = "password"
		default:
			v.Auth = "token"
		}
	}
	var html strings.Builder
	if err := torrentSetupFields.Execute(&html, v); err != nil {
		return "", err
	}
	return html.String(), nil
}

func (a *App) torrentSetup(ctx context.Context, u user) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	// Read both profiles in one statement, even during a client switch.
	rows, err := a.query(ctx, "SELECT id,config FROM services WHERE id IN ('torrent','torrent_alt')")
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, r := range rows {
		configs[str(r, "id")] = decode(r["config"])
	}
	active, other := configs["torrent"], configs["torrent_alt"]
	current := torrentClient(active)
	view := M{"client": current, "enabled": enabled(active, "torrent")}
	lang := a.interfaceLanguage(ctx, u)
	incoming := os.Getenv("INCOMING_DIR") != ""
	for _, client := range []string{"qbittorrent", "transmission"} {
		var c M
		switch client {
		case current:
			c = active
		case torrentClient(other):
			c = other
		}
		fields, err := torrentFields(lang, client, c, incoming)
		if err != nil {
			return nil, err
		}
		view[client] = fields
	}
	return view, nil
}
