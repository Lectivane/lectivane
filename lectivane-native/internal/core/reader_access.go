package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

var sharedKinds = []formOption{{"book", "Livres numériques"}, {"audio", "Livres audio"}, {"manga", "Mangas"}, {"bd", "Bandes dessinées"}}

// A profile can narrow access to shared copies. It never grants a blocked
// category, enables an external source, or overwrites the delivery policy.
func sharedKey(kind string) string { return "shared" + strings.ToUpper(kind[:1]) + kind[1:] }

func sharedRules(rules M) M {
	out := combine(rules)
	for _, k := range sharedKinds {
		mode := permission(rules, k.value)
		if rules["sharing"] == "catalog" || rules[sharedKey(k.value)] == false {
			mode = "deny"
		}
		out[k.value] = mode
	}
	return out
}

// Missing policy rows are normal for existing accounts. A failed read or
// malformed row must never reopen a download that was explicitly blocked.
func (a *App) libraryRules(ctx context.Context, uid int64) M {
	var raw string
	var rules M
	err := a.db.QueryRowContext(ctx, "SELECT coalesce(p.rules,'{}') FROM users u LEFT JOIN policies p ON p.user_id=u.id WHERE u.enabled=1 AND u.id=?", uid).Scan(&raw)
	if err != nil || json.Unmarshal([]byte(raw), &rules) != nil || rules == nil {
		return sharedRules(M{"sharing": "catalog"})
	}
	return sharedRules(rules)
}

func updateSharedRules(rules, b M) error {
	if v, ok := b["sharing"]; ok {
		if v != "catalog" && v != "library" {
			return invalid
		}
		rules["sharing"] = v
	}
	for _, k := range sharedKinds {
		key := sharedKey(k.value)
		if v, ok := b[key]; ok {
			if _, ok := v.(bool); !ok {
				return invalid
			}
			rules[key] = v
		}
	}
	return nil
}

// Import profiles are scoped to one manager, one connector and its server.
// The same default applies when a library creates a reader on first login.
func importProfile(mode string, kinds M) (M, error) {
	profile := M{"sharing": "library"}
	switch mode {
	case "catalog":
		profile["sharing"] = "catalog"
	case "library":
	case "custom":
		if len(kinds) != len(sharedKinds) {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	for _, k := range sharedKinds {
		allowed := true
		if mode == "custom" {
			var ok bool
			allowed, ok = kinds[k.value].(bool)
			if !ok {
				return nil, invalid
			}
		}
		profile[sharedKey(k.value)] = allowed
	}
	return profile, nil
}

func defaultProfile(db accessReader, manager int64, provider, server string) (M, error) {
	var raw string
	err := db.QueryRowContext(context.Background(), "SELECT profile FROM reader_import_profiles WHERE manager=? AND provider=? AND server=?", manager, provider, server).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var profile M
	if json.Unmarshal([]byte(raw), &profile) != nil || profile["sharing"] == nil {
		return nil, invalid
	}
	return profile, nil
}

func rememberProfile(tx *sql.Tx, u user, s directoryPreview, input M) (M, error) {
	if input == nil {
		return defaultProfile(tx, u.ID, s.provider, s.base)
	}
	profile, err := importProfile(str(input, "mode"), obj(input["kinds"]))
	if err != nil {
		return nil, err
	}
	if remember, ok := input["remember"].(bool); !ok {
		return nil, invalid
	} else if remember {
		_, err = tx.Exec("INSERT OR REPLACE INTO reader_import_profiles(manager,provider,server,profile) VALUES(?,?,?,?)", u.ID, s.provider, s.base, encoded(profile))
	} else {
		_, err = tx.Exec("DELETE FROM reader_import_profiles WHERE manager=? AND provider=?", u.ID, s.provider)
	}
	return profile, err
}

func sharedException(rules M) bool {
	if rules["sharing"] == "catalog" {
		return true
	}
	for _, k := range sharedKinds {
		if rules[sharedKey(k.value)] == false || permission(rules, k.value) == "deny" {
			return true
		}
	}
	return false
}
