package core

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DeploymentDefaults supplies fallbacks. Starting a container never rewrites
// an existing owner's settings, library schedules or reader profiles.
type DeploymentDefaults struct {
	databaseURL         string
	guidedPostgres      bool
	language            string
	syncMinutes         *int64 // zero means manual, nil means unspecified
	parallel, mailMaxMB int64
	publicURL           string
	sourceURL           string
	coverMaxMB          int64
}

// ReadDeployment validates the environment before opening the database.
// Never include the contents of a malformed URL in a startup error.
func ReadDeployment(getenv func(string) string) (DeploymentDefaults, error) {
	var d DeploymentDefaults
	dbURL, err := databaseURL(getenv)
	if err != nil {
		return d, err
	}
	d.databaseURL = dbURL
	if zone := getenv("TZ"); zone != "" {
		if _, err := time.LoadLocation(zone); err != nil || zone == "Local" {
			return d, fmt.Errorf("TZ doit être un fuseau horaire IANA valide, par exemple Europe/Paris ou UTC")
		}
	}
	d.language = strings.ToLower(strings.TrimSpace(getenv("LECTIVANE_DEFAULT_LANGUAGE")))
	if d.language != "" && !validInterfaceLanguage(d.language) {
		return d, fmt.Errorf("LECTIVANE_DEFAULT_LANGUAGE doit valoir fr, en, it, es ou pt")
	}
	if raw := strings.TrimSpace(getenv("LECTIVANE_SYNC_MINUTES")); raw != "" {
		minutes, err := syncMinutes(raw)
		if err != nil {
			return d, fmt.Errorf("LECTIVANE_SYNC_MINUTES doit valoir 0 ou un nombre entier de 5 à 10080")
		}
		d.syncMinutes = &minutes
	}
	for _, v := range []struct {
		name string
		max  int64
		out  *int64
	}{
		{"LECTIVANE_PARALLEL_DOWNLOADS", 8, &d.parallel},
		{"LECTIVANE_MAIL_MAX_MB", 100, &d.mailMaxMB},
		{"LECTIVANE_COVER_CACHE_MAX_MB", 8192, &d.coverMaxMB},
	} {
		if raw := strings.TrimSpace(getenv(v.name)); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 || n > v.max {
				return d, fmt.Errorf("%s doit être un entier de 1 à %d", v.name, v.max)
			}
			*v.out = n
		}
	}
	base, err := mailLinkBase(getenv("LECTIVANE_PUBLIC_URL"))
	if err != nil {
		return d, fmt.Errorf("LECTIVANE_PUBLIC_URL doit être une adresse HTTPS sans chemin, identifiants ni paramètres, par exemple https://livres.example.org")
	}
	d.publicURL = base
	if raw := strings.TrimSpace(getenv("LECTIVANE_SOURCE_URL")); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(raw, "#\\ ") {
			return d, fmt.Errorf("LECTIVANE_SOURCE_URL doit être une adresse HTTPS publique sans identifiants, paramètres ni fragment")
		}
		d.sourceURL = u.String()
	}
	return d, nil
}

func (d DeploymentDefaults) initialSyncMinutes() int64 {
	if d.syncMinutes != nil {
		return *d.syncMinutes
	}
	return defaultSyncMinutes
}

func (d DeploymentDefaults) scheduler(saved M) M {
	settings := combine(defs.Scheduler)
	if d.parallel > 0 {
		settings["parallel"] = d.parallel
	}
	return combine(settings, saved)
}

// Only prefill a new SMTP configuration. A blank saved linkBase is a deliberate
// opt-out. The worker always uses the settings confirmed in the SMTP form.
func (d DeploymentDefaults) mailForm(saved M) M {
	if len(saved) != 0 {
		return combine(defs.Mail, saved)
	}
	defaults := combine(defs.Mail)
	if d.mailMaxMB > 0 {
		defaults["maxMB"] = d.mailMaxMB
	}
	if d.publicURL != "" {
		defaults["linkBase"] = d.publicURL
	}
	return defaults
}
