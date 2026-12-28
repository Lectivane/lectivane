package core

import (
	"context"
	_ "embed"
	"html/template"
	"strings"
)

//go:embed mcp_setup.html
var mcpGuideHTML string

var mcpGuide = template.Must(template.New("mcp").Funcs(template.FuncMap{"tr": interfaceText}).Parse(mcpGuideHTML))

// Never pass a key, request headers or a server URL to the template. The
// browser supplies the current origin and fills the one-time password field.
type mcpSetupView struct {
	Lang                                         string
	Enabled, Proposals, Online, Offline, Created bool
}

func (v mcpSetupView) render() (M, error) {
	var html strings.Builder
	if err := mcpGuide.Execute(&html, v); err != nil {
		return nil, err
	}
	return M{"panel": html.String(), "enabled": v.Enabled}, nil
}

func (a *App) mcpSetup(ctx context.Context, u user) (M, error) {
	if !a.canManageInstance(u) {
		return nil, forbidden
	}
	v := mcpSetupView{Lang: a.interfaceLanguage(ctx, u), Offline: a.cfg.Offline}
	err := a.db.QueryRowContext(ctx, `SELECT count(*),coalesce(max(proposals),0),coalesce(max(online),0) FROM mcp_access`).Scan(&v.Enabled, &v.Proposals, &v.Online)
	if err != nil {
		return nil, err
	}
	return v.render()
}
