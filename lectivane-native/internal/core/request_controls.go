package core

import (
	"context"
	"slices"
)

func requesterMayCancel(u user, r M, phase any) bool {
	return number(r["user_id"]) == u.ID && (r["status"] == "pending" || r["status"] == "waiting" && phase != nil)
}

func cancellableState(r M) bool {
	return among(str(r, "status"), "pending", "waiting", "queued", "failed") ||
		r["status"] == "running" && localTransfer(str(r, "source"))
}

func requestDeliveryAllowed(r, rules M) bool {
	return requestKind(r) != "review" && permission(rules, requestKind(r)) != "deny"
}

func acceptsDelivery(c M, category string) bool {
	return yes(c["enabled"]) && slices.Contains(stringsOf(c["formats"]), category)
}

// The activity endpoint sends the same capabilities as the full state.
// Load service settings once per refresh. Never append settings to a request.
func (a *App) requests(ctx context.Context, u user) ([]M, error) {
	return a.visibleRequests(ctx, u, 0)
}

func (a *App) visibleRequests(ctx context.Context, u user, id int64) ([]M, error) {
	configs, err := a.requestConfigs(ctx, u)
	if err != nil {
		return nil, err
	}
	return a.requestList(ctx, u, configs, id)
}

func (a *App) requestConfigs(ctx context.Context, u user) (map[string]M, error) {
	rows, err := a.query(ctx, "SELECT id,config FROM services WHERE id='smtp' OR (?=1 AND (id LIKE 'send%' OR id IN ('torrent','torrent_alt')))", u.Admin)
	if err != nil {
		return nil, err
	}
	configs := map[string]M{}
	for _, row := range rows {
		configs[str(row, "id")] = decode(row["config"])
	}
	return configs, nil
}

// Rows are newest first and already filtered for this viewer. Keep the
// notice and its action on the same request, including after an activity
// refresh. An actionable transfer takes precedence over a read-only notice.
func markBookNotices(rows []M) {
	type notice struct {
		row      M
		priority int
	}
	best := make(map[[2]string]notice)
	for _, r := range rows {
		kind, priority := "", 0
		switch {
		case r["status"] == "waiting" && yes(r["packReview"]):
			kind, priority = "pack", 2
		case r["status"] == "done" && yes(r["external"]) && str(r, "filename") == "":
			kind, priority = "transfer", 1
		default:
			continue
		}
		if yes(r["canPickTorrent"]) {
			priority += 2
		}
		key := [2]string{str(obj(r["book"]), "id"), str(r, "format")}
		previous := best[key]
		if previous.priority >= priority || key[0] == "" {
			continue
		}
		delete(previous.row, "bookNotice")
		r["bookNotice"] = kind
		best[key] = notice{r, priority}
	}
}

type requestControls struct {
	viewer       user
	centralized  bool
	review       torrentReview
	mail         M
	destinations []M
}

func (a *App) requestControls(ctx context.Context, u user, configs map[string]M) requestControls {
	c := requestControls{viewer: u, centralized: a.ownerID.Load() > 0, review: a.torrentReviewFor(ctx, u, configs), mail: a.cfg.Defaults.mailForm(configs["smtp"])}
	if u.Admin == 1 {
		for _, d := range defs.Destinations {
			key := str(d, "id")
			if config := configs["send"+key]; yes(config["enabled"]) {
				c.destinations = append(c.destinations, combine(d, config, M{"id": key}))
			}
		}
	}
	return c
}

// A live activity update must not need a separate directory lookup. Return
// only the available action, never another reader's delivery addresses.
func (c requestControls) mailOptions(r M) {
	address, device := str(r, "recipientAddress"), str(r, "recipientDevice")
	private := c.viewer.Admin == 1 && yes(r["privateRecipient"])
	delete(r, "recipientAddress")
	delete(r, "recipientDevice")
	delete(r, "privateRecipient")
	limit := number(c.mail["maxMB"])
	if r["status"] != "done" || !yes(r["hasRecipient"]) || !acceptsDelivery(c.mail, str(r, "format")) || limit <= 0 || number(r["bytes"]) <= limit*1048576 {
		return
	}
	r["mailLimitMB"] = limit
	if !private && yes(r["canMail"]) && str(r, "filename") != "" && allowMailLink(M{"address": address, "device": device, "linkBase": c.mail["linkBase"]}) {
		r["recipientMailLink"] = true
	}
}

// Presentation hints only. Commands always re-read the current row, route,
// permissions and client before changing any request or sending a file.
func (c requestControls) apply(r, rules M, deliveries []M, enabled, hasRecipient bool) deliveryProgress {
	u := c.viewer
	mine := number(r["user_id"]) == u.ID
	handler := canHandle(u, r)
	status := str(r, "status")
	book := obj(r["book"])
	local := str(r, "filename") != ""
	deliverable := status == "done" && (local || yes(r["external"]))
	allowed := requestDeliveryAllowed(r, rules)
	p := deliverySummary(r, deliveries)
	if handler && u.Admin == 1 {
		deliveryActions(r, deliveries)
	}
	r["canDelete"] = mayRemoveRequest(u, number(r["user_id"]), status) &&
		(status != "waiting" || r["selection"] != "searching") && !p.sending
	if requesterMayCancel(u, r, r["selection"]) || handler && cancellableState(r) {
		r["canCancel"] = true
	}
	if handler && u.Admin == 1 && number(r["responsible"]) == 0 && r["format"] == "book" &&
		(among(status, "pending", "waiting", "failed") || deliverable) && !p.started {
		r["canClassify"] = true
	}
	if handler && status == "failed" && r["source"] == "torrent" && (r["torrentClient"] != "transmission" || yes(r["tracked"])) {
		r["canRecover"] = true
	}
	if status == "waiting" && r["selection"] == "review" {
		if u.Admin == 1 && handler && (mine || !c.centralized) && !yes(book["provisional"]) && permission(rules, requestKind(r)) == "auto" {
			r["canReselect"] = true
		}
		if u.Admin != 1 && mine && r["selectionLabel"] != packReview && canLaunch(u, rules, requestKind(r)) {
			r["canChoose"] = true
		}
	}
	if enabled && allowed && rules["torrent"] != "deny" && c.review.allows(u, r, book, p.sending) {
		r["canPickTorrent"] = true
	}
	if !deliverable || u.Admin != 1 && !mine {
		return p
	}
	if local && (u.Admin == 1 || allowed) {
		r["canDownload"] = true
	}
	if !enabled || !allowed {
		return p
	}
	if hasRecipient && !p.mailing && acceptsDelivery(c.mail, str(r, "format")) {
		r["canMail"] = true
	}
	if u.Admin != 1 {
		return p
	}
	var targets []string
	for _, d := range c.destinations {
		id := str(d, "id")
		if acceptsDelivery(d, requestKind(r)) && !slices.ContainsFunc(deliveries, func(v M) bool {
			return v["target"] == id && v["status"] != "failed"
		}) {
			targets = append(targets, id)
		}
	}
	if len(targets) > 0 {
		r["sendTargets"] = targets
	}
	return p
}
