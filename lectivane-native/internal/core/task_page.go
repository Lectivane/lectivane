package core

import (
	"context"
	"net/url"
	"slices"
)

const taskPageSize = 40

// Normal clients only need the menu for the page they are looking at.
// Keep the full API for clients that do not opt in to the compact view.
func (a *App) taskPage(ctx context.Context, u user, q url.Values, lang string, root M) error {
	route := q.Get("tasks")
	if route == "" {
		return nil
	}
	rows, _ := root["requests"].([]M)
	if among(route, "requests", "queue") && (route != "queue" || u.Admin == 1) {
		queue := route == "queue"
		tab := q.Get("filter")
		if !slices.ContainsFunc(taskTabs(u.Admin == 1, queue), func(o formOption) bool { return o.value == tab }) {
			tab = "all"
		}
		items, index, pages := taskWindow(rows, queue, tab, number(q.Get("page")), number(q.Get("focus")))
		v := taskContext{admin: u.Admin == 1, queue: queue, paused: yes(root["paused"]), inventories: obj(root["inventories"]), labels: deliveryLabels(items, lang), copies: obj(root["requestCopies"])}
		if u.Role == "owner" && v.admin {
			v.ownerID = u.ID
		}
		if root["inventories"] == nil {
			if err := a.taskInventory(ctx, &v, items); err != nil {
				return err
			}
		}
		if root["requestCopies"] == nil && slices.ContainsFunc(items, func(r M) bool { return among(str(r, "status"), "pending", "waiting", "failed") }) {
			// A previous response may have acknowledged the inventory. Resolve only
			// the visible page here, never a request from another reader.
			links := root["seriesLinks"]
			if links == nil {
				var err error
				links, err = a.query(ctx, seriesLinksSQL)
				if err != nil {
					return err
				}
			}
			data := M{"seriesLinks": links, "requests": items}
			if err := a.addLibraryVolumes(ctx, u.ID, "", "", data); err != nil {
				return err
			}
			v.copies = obj(data["requestCopies"])
		}
		p := panel{lang: lang}
		p.taskHeading(v, tab, number(obj(root["requestTotals"])["pending"]))
		if len(items) == 0 {
			p.emptyTasks(queue, tab)
		} else {
			p.WriteString(`<div class="rows taskList">`)
			for _, r := range items {
				p.taskCard(v, r)
			}
			p.WriteString("</div>")
			if pages > 1 {
				p.pageNavigation("taskPage", "Demandes", index, pages)
			}
		}
		page := M{"account": u.ID, "route": route, "tab": tab, "index": index}
		if a.ownerID.Load() != 0 && !queue && tab == "all" && index == 0 {
			if err := a.followingPage(ctx, u, &p, page); err != nil {
				return err
			}
		}
		page["html"] = p.String()
		root["taskPage"] = page
	}
	total, done := 0, 0
	for i, r := range rows {
		if number(r["user_id"]) == u.ID {
			total++
			if r["status"] == "done" {
				done++
			}
		}
		if route == "brief" {
			rows[i] = taskReference(r)
			continue
		}
		// The card and notification views already consumed the delivery details.
		// Keep the exact edition and the offer fields used by the interactive dialogs.
		for _, key := range []string{"menu", "steps", "phase", "progress", "bytes", "tracked", "selected", "selectionLabel", "selection", "chosenLabel", "classification", "classifiedBy", "tabs", "error", "reason", "releasedAt", "external", "mailRequested", "mailLimitMB", "mailWarning", "canDelete", "canClassify", "canChoose", "canCancel", "unassigned", "latestImport", "catalogueWarning", "created", "updated", "filename", "torrentClient", "packReview", "name", "category"} {
			delete(r, key)
		}
		if str(r, "bookNotice") != "" {
			entries, _ := r["imports"].([]M)
			r["deliveryFailed"] = slices.ContainsFunc(entries, func(item M) bool { return item["status"] == "failed" })
		}
		delete(r, "imports")
	}
	totals := obj(root["requestTotals"])
	if totals != nil {
		totals["mine"] = total
		totals["completed"] = done
	}
	delete(root, "deliveryLabels")
	delete(root, "confirmations")
	delete(root, "requestCopies")
	return nil
}

// Filtering before pagination keeps the count and navigation consistent
// while an import can participate in more than one tab.
func taskWindow(rows []M, queue bool, tab string, requested, focus int64) ([]M, int, int) {
	count := 0
	for _, r := range rows {
		if !taskMatch(r, queue, tab) {
			continue
		}
		if focus > 0 && number(r["id"]) == focus {
			requested = int64(count / taskPageSize)
		}
		count++
	}
	pages := max(1, (count+taskPageSize-1)/taskPageSize)
	index := int(max(0, min(requested, int64(pages-1))))
	skip := index * taskPageSize
	items := make([]M, 0, min(count, taskPageSize))
	for _, r := range rows {
		if !taskMatch(r, queue, tab) {
			continue
		}
		if skip > 0 {
			skip--
			continue
		}
		items = append(items, r)
		if len(items) == taskPageSize {
			break
		}
	}
	return items, index, pages
}

func (p *panel) pageNavigation(action, label string, index, pages int) {
	p.WriteString(`<nav class="reviewPages" aria-label="` + p.label(label) + `">`)
	if index > 0 {
		p.button(action, "Précédent", "ChevronLeft", `data-id="`+text(index-1)+`"`)
	}
	p.WriteString(`<span role="status">` + text(index+1) + " / " + text(pages) + "</span>")
	if index+1 < pages {
		p.button(action, "Suivant", "ChevronRight", `data-id="`+text(index+1)+`"`)
	}
	p.WriteString("</nav>")
}

func (a *App) taskInventory(ctx context.Context, v *taskContext, items []M) error {
	ids := []string{"scheduler"}
	for _, r := range items {
		imports, _ := r["imports"].([]M)
		for _, item := range imports {
			target := str(item, "target")
			if libraryID(target) && !slices.Contains(ids, target) {
				ids = append(ids, target)
			}
		}
	}
	meta, err := a.query(ctx, `SELECT id,config,synced,problem,sync_minutes,sync_failed FROM services WHERE id IN (SELECT value FROM json_each(?))`, encoded(ids))
	if err != nil {
		return err
	}
	var scheduler M
	for _, row := range meta {
		id, c := str(row, "id"), decode(row["config"])
		if id == "scheduler" {
			scheduler = c
			continue
		}
		if enabled(c, id) {
			status := a.syncStatus(id, row, c)
			status["failed"] = !yes(status["syncing"]) && str(row, "problem") != ""
			v.inventories[id] = status
		}
	}
	v.paused = yes(a.cfg.Defaults.scheduler(scheduler)["paused"])
	return nil
}
