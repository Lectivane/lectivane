package core

import "strings"

// Delivery and transfer lifecycles overlap. A failed mail does not erase
// a successful import, and an accepted upload still needs confirmation.
type deliveryProgress struct {
	anyDelivery, sending, started, mailing bool
	failed, verifying, deferred            bool
	hasLibrary, unconfirmed                bool
	mail                                   string
}

func deliverySummary(r M, deliveries []M) deliveryProgress {
	p := deliveryProgress{anyDelivery: len(deliveries) > 0}
	latest := number(r["updated"])
	for i, item := range deliveries {
		// Prefer the first import on equal timestamps, matching target order.
		if at := number(item["updated"]); at > latest || at == latest && item["updated"] != nil && r["latestImport"] == nil {
			r["latestImport"] = i
			latest = at
		}
		if str(item, "warning") != "" {
			r["catalogueWarning"] = true
		}
		status := str(item, "status")
		p.sending = p.sending || among(status, "queued", "running", "deferred")
		p.started = p.started || !among(status, "failed", "oversize")
		p.verifying = p.verifying || among(status, "accepted", "delivered")
		p.deferred = p.deferred || status == "deferred"
		if item["target"] == "email" {
			p.mail = status
			p.mailing = among(status, "queued", "running")
		} else if status != "declined" {
			p.hasLibrary = true
			p.unconfirmed = p.unconfirmed || !among(status, "present", "confirmed")
		}
		if status == "failed" {
			p.failed = true
			explainImportFailure(r, item)
		}
	}
	return p
}

// Keep stored diagnostics intact. Old import jobs predate typed errors.
func explainImportFailure(r, item M) {
	message := str(item, "error")
	if item["target"] == "grimmory" {
		if strings.Contains(message, "HTTP 413") {
			item["importHelp"] = true
			if !strings.Contains(message, "Mio") {
				item["problem"] = "tooLarge"
				return
			}
		} else if strings.Contains(message, "HTTP 404") {
			item["importHelp"] = true
			if message == "HTTP 404" {
				item["problem"] = "notFound"
				return
			}
		}
	}
	if str(r, "filename") != "" && yes(r["external"]) && (strings.Contains(message, "Plusieurs livres") || strings.Contains(message, "taille ou le nombre de fichiers")) {
		item["problem"] = "retryLocal"
	}
}

// A completed transfer stays in the queue history while its deliveries
// can put it in several request tabs at once.
func (p deliveryProgress) tabs(status string, searching bool) []string {
	var tabs []string
	switch status {
	case "queued", "running", "waiting":
		tabs = []string{"accepted", "active"}
		if !searching || status != "waiting" {
			tabs = append(tabs, status)
		}
	case "done":
		tabs = []string{"accepted"}
		if p.sending || p.verifying {
			tabs = append(tabs, "active")
		}
		if p.sending {
			tabs = append(tabs, "transferring")
		}
		if !p.sending && !p.verifying && !p.failed {
			tabs = append(tabs, "done")
		}
	case "failed":
		tabs = []string{"accepted", "failed"}
	default:
		if !p.sending && !p.failed {
			return nil
		}
		tabs = []string{status}
	}
	if p.failed && status != "failed" {
		tabs = append(tabs, "failed")
	}
	if p.sending && !among(status, "done", "queued", "running", "waiting") {
		tabs = append(tabs, "active")
	}
	return tabs
}

func (p deliveryProgress) phase(r M) string {
	switch r["status"] {
	case "pending":
		if yes(r["unassigned"]) {
			return "unassigned"
		}
	case "waiting":
		switch {
		case yes(r["packReview"]):
			return "pack"
		case r["selection"] == "searching":
			return "searching"
		case yes(r["canChoose"]):
			return "choose"
		}
	case "done":
		switch {
		case p.failed:
			return "deliveryFailed"
		case p.verifying:
			return "verifying"
		case p.deferred:
			return "deferred"
		case p.sending:
			return "sending"
		case !p.anyDelivery:
			if str(r, "filename") != "" {
				return "local"
			}
			if yes(r["external"]) {
				return "external"
			}
			return "obtained"
		}
	}
	return ""
}

// Only visible, already redacted requests reach this method.
func (p deliveryProgress) project(r M, admin bool) {
	status := str(r, "status")
	done := status == "done"
	if tabs := p.tabs(status, r["selection"] == "searching"); len(tabs) > 0 {
		r["tabs"] = tabs
	}
	if phase := p.phase(r); phase != "" {
		r["phase"] = phase
	}
	if p.mail == "" && yes(r["mailWanted"]) && among(status, "pending", "waiting", "queued", "running") {
		r["mailRequested"] = true
	}
	if admin || among(status, "cancelled", "rejected") || r["phase"] == "obtained" {
		return
	}
	steps := M{"request": status != "pending", "transfer": done}
	if p.hasLibrary {
		steps["library"] = !p.unconfirmed
	}
	if p.mail != "oversize" && (p.mail != "" || yes(r["mailWanted"]) && !done) {
		steps["mail"] = among(p.mail, "mailed", "linked")
	}
	r["steps"] = steps
}

func requestTotals(rows []M, admin bool) M {
	var pending, active, review, failed, deliveries int
	var warning string
	for _, r := range rows {
		switch r["status"] {
		case "pending":
			pending++
		case "waiting", "queued", "running":
			active++
		}
		if !admin {
			continue
		}
		if r["status"] == "waiting" && r["selection"] != "searching" {
			review++
		}
		// Count a request once even if two independent deliveries fail.
		broken := false
		imports, _ := r["imports"].([]M)
		for _, d := range imports {
			if d["status"] == "failed" {
				broken = true
			}
			if warning == "" && d["target"] == "grimmory" {
				warning = str(d, "warning")
			}
		}
		if broken {
			deliveries++
		}
		if broken || r["status"] == "failed" {
			failed++
		}
	}
	counts := M{"pending": pending, "requests": pending, "queue": active}
	if !admin {
		counts["requests"] = pending + active
		return counts
	}
	counts["review"] = review
	counts["failed"] = failed
	counts["deliveryFailures"] = deliveries
	if warning != "" {
		counts["grimmoryWarning"] = warning
	}
	return counts
}
