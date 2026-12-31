package core

import (
	"regexp"
	"strconv"
	"strings"
)

// These are the conflict targets and non-key columns of the application's
// REPLACE statements. EXCLUDED includes defaults for omitted columns.
var pgUpserts = map[string]struct{ keys, values string }{
	"analysis_dismissals":    {"origin,book_id,format", "signature"},
	"analysis_summary":       {"singleton", "data"},
	"automatic_art":          {"book_id", "hash,picture,credit,page,attempted,work"},
	"autoselect":             {"request_id", "phase,label"},
	"checksums":              {"request_id", "digest"},
	"discovery_feeds":        {"id", "ids,refreshed,attempted,failed"},
	"discovery_layouts":      {"owner", "layout"},
	"highlight_captions":     {"book_id", "title,author,description"},
	"library_public":         {"book_id", "data,path"},
	"library_transfers":      {"target,book_id,format", "updated"},
	"manager_handoffs":       {"server", "recipient,revision,proposed_at"},
	"manager_links":          {"server", "manager,base,subject,login"},
	"mcp_lookups":            {"record", "data,expires"},
	"mfa_setup":              {"token", "expires,secret"},
	"mfa_webauthn":           {"token", "origin,mode,data,expires"},
	"native_sync":            {"id", "skipped"},
	"openverse_queries":      {"query", "data,expires"},
	"outputs":                {"request_id", "client_path"},
	"plex_invitations":       {"source", "manager,token_hash,expires"},
	"policies":               {"user_id", "rules,daily"},
	"proposals":              {"request_id", "label,data,expires"},
	"reader_import_profiles": {"manager,provider", "server,profile"},
	"reader_shelf":           {"user_id,book_id", "state,updated"},
	"reading_languages":      {"user_id", "language"},
	"reception_choices":      {"target", "manager,mode,notify"},
	"recipients":             {"user_id", "address,automatic,device"},
	"services":               {"id", "config,synced,problem,sync_minutes,sync_failed,refresh_series"},
}

var (
	pgMarkers = regexp.MustCompile(`'(?:''|[^'])*'|"(?:""|[^"])*"|--[^\n]*|/\*(?s:.*?)\*/|\?[0-9]*`)
	pgArrays  = regexp.MustCompile(`(?s)json_group_array\((.+?)\) FROM `)
	pgAlias   = regexp.MustCompile(`\bAS ([a-z]\w*[A-Z]\w*)\b`)
	pgNumber  = regexp.MustCompile(`json_extract\(([\w.]+),'\$\.(enabled|onlyImported|allowLogin|provisional|distant|size|series|shelf)'\)`)
	pgIDSet   = regexp.MustCompile(`\b([uria]\.id) IN\s*\(SELECT value FROM json_each`)
	pgPrefix  = regexp.MustCompile(`\bb\.id GLOB '([a-z]+):\*'`)
	pgName    = regexp.MustCompile(`\b((?:u\.)?name|l\.login_name|login_name|r\.address|device)=(\$\d+)( COLLATE NOCASE)?`)
	pgCommon  = strings.NewReplacer(
		"length(CAST(b.data AS BLOB))", "octet_length(b.data)",
		"length(CAST(data AS BLOB))", "octet_length(data)",
		"books b JOIN library l JOIN", "books b CROSS JOIN library l JOIN",
		"books b JOIN requests r JOIN", "books b CROSS JOIN requests r JOIN",
		"coalesce(?,?)", "coalesce(?::bigint,?::bigint)",
		"'event',?1", "'event',?1::text",
		"0 AS personal FROM users", "false AS personal FROM users",
		"s.retired OR", "s.retired<>0 OR", "NOT s.approved", "s.approved=0", "NOT m.enabled", "m.enabled=0",
		"s.approved AND", "s.approved<>0 AND", "s.receive AND", "s.receive<>0 AND", "NOT s.retired", "s.retired=0",
		"u.enabled AND", "u.enabled<>0 AND", "m.enabled AND", "m.enabled<>0 AND",
		"source IS NOT 'deposit'", "source IS DISTINCT FROM 'deposit'",
		"remote IS ?", "remote IS NOT DISTINCT FROM ?",
		"i.file_override IS n.file_override", "i.file_override IS NOT DISTINCT FROM n.file_override",
		" ON 1 ", " ON true ", " ON 1\n", " ON true\n",
		" JOIN notification_routes n WHERE", " CROSS JOIN notification_routes n WHERE",
		" JOIN json_each(", " CROSS JOIN lv_each(",
		"json_each(", "lv_each(", "json_extract(payload,'$.id')", "lv_number(payload,'$.id')",
		"json_extract(", "lv_item(", "json_set(", "lv_location(",
		"json_array(", "json_build_array(", "json_object(", "json_build_object(",
		"json_group_array(", "json_agg(",
		"instr(", "strpos(",
		"min(daily,", "least(daily,", "min(volume_mb,", "least(volume_mb,",
		"min(?7,max(0,", "least(?7,greatest(0,",
		"max((SELECT highest", "greatest((SELECT highest", "max(highest,", "greatest(highest,",
		"max(coalesce(bytes,", "greatest(coalesce(bytes,",
		"max(seen,excluded.seen)", "greatest(profiles.seen,excluded.seen)",
		" COLLATE BINARY", ` COLLATE "C"`,
		"u.name COLLATE NOCASE", "lower(u.name)",
		"'time',?3", "'time',?3::text", "'time',?", "'time',?::text",
		"nullif(?5,''),1)", "nullif(?5,''),true)",
	)
)

// Numbered SQLite arguments may be repeated or used out of order. Neither a
// question mark inside a quoted literal nor bound user data can become SQL.
func pgBind(q string) string {
	high := 0
	return pgMarkers.ReplaceAllStringFunc(q, func(token string) string {
		if token[0] != '?' {
			return token
		}
		n := high + 1
		if len(token) > 1 {
			n, _ = strconv.Atoi(token[1:])
		}
		high = max(high, n)
		return "$" + strconv.Itoa(n)
	})
}

func pgSQL(q string) string {
	q = strings.TrimSpace(q)
	if strings.Contains(q, " GLOB ") {
		q = pgPrefix.ReplaceAllString(q, "b.id LIKE '$1:%'")
	}
	if strings.Contains(q, "json_group_array") {
		q = pgArrays.ReplaceAllString(q, "coalesce(json_agg($1),'[]'::json) FROM ")
	}
	if strings.Contains(q, "json_extract") {
		q = pgNumber.ReplaceAllStringFunc(q, func(s string) string { return "lv_number" + s[len("json_extract"):] })
	}
	if strings.Contains(q, "json_each") {
		q = pgIDSet.ReplaceAllString(q, "$1 IN (SELECT value::bigint FROM json_each")
	}
	if strings.Contains(q, " AS ") {
		q = pgAlias.ReplaceAllString(q, `AS "$1"`)
	}
	q = pgCommon.Replace(q)
	if strings.Contains(q, "?") {
		q = pgBind(q)
	}
	if strings.Contains(q, "name=") || strings.Contains(q, "COLLATE NOCASE") {
		q = pgName.ReplaceAllStringFunc(q, func(s string) string {
			if strings.HasPrefix(s, "login_name=") && !strings.HasSuffix(s, "NOCASE") {
				return s
			}
			if strings.HasPrefix(q, "UPDATE users SET "+s+" WHERE") {
				return s
			}
			key, value, _ := strings.Cut(strings.TrimSuffix(s, " COLLATE NOCASE"), "=")
			if key != "name" && key != "u.name" && !strings.HasSuffix(s, "NOCASE") {
				return s
			}
			return `lower(` + key + ` COLLATE "C")=lower(` + value + ` COLLATE "C")`
		})
	}
	if rest, ok := strings.CutPrefix(q, "INSERT OR IGNORE INTO "); ok {
		return "INSERT INTO " + rest + " ON CONFLICT DO NOTHING"
	}
	if rest, ok := strings.CutPrefix(q, "INSERT OR REPLACE INTO "); ok {
		end := strings.IndexAny(rest, " (\n")
		if end < 0 {
			return q
		}
		if spec, known := pgUpserts[rest[:end]]; known {
			fields := strings.Split(spec.values, ",")
			for i, col := range fields {
				fields[i] = col + "=excluded." + col
			}
			return "INSERT INTO " + rest + " ON CONFLICT (" + spec.keys + ") DO UPDATE SET " + strings.Join(fields, ",")
		}
	}
	return q
}
