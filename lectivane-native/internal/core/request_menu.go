package core

// Only send action identifiers. The UI supplies the localized labels, icons,
// confirmations and the link to any copy found in the current inventory.
// Delegated and unassigned reviews take precedence over that link.
type requestMenu struct {
	Main     []string `json:"main,omitempty"`
	More     []string `json:"more,omitempty"`
	Priority bool     `json:"priority,omitempty"`
}

func (m *requestMenu) add(action string) {
	if len(m.Main) < 2 {
		m.Main = append(m.Main, action)
	} else {
		m.More = append(m.More, action)
	}
}

func (m *requestMenu) search(r M) {
	if yes(r["canPickTorrent"]) {
		m.add("checkPack")
	}
	if str(r, "proposal") != "" {
		m.add("examine")
	} else {
		m.add("search")
	}
}

// Choose both the mail command and its explanation from the same authorized
// delivery snapshot. An oversize attachment is distinct from a failed transfer.
func (m *requestMenu) delivery(r M) {
	local := str(r, "filename") != ""
	limited := number(r["mailLimitMB"]) > 0
	link := local && yes(r["recipientMailLink"])
	imports, _ := r["imports"].([]M)
	var mail string
	for _, item := range imports {
		if item["target"] == "email" {
			mail = str(item, "status")
			break
		}
	}
	linkSent := mail == "linked" && link
	if mail == "oversize" || limited && (local || yes(r["external"])) &&
		!among(mail, "queued", "running") && !linkSent {
		r["mailWarning"] = "limit"
		if mail == "oversize" {
			r["mailWarning"] = "unsent"
		}
	}
	if yes(r["canDownload"]) {
		m.add("download")
	}
	targets, _ := r["sendTargets"].([]string)
	if len(targets) > 0 && local {
		m.add("sendFile")
	}
	if yes(r["canMail"]) {
		switch {
		case linkSent:
			m.add("resendLink")
		case link:
			m.add("sendLink")
		case limited:
			m.add("mailDisabled")
		case among(mail, "mailed", "linked"):
			m.add("resendMail")
		default:
			m.add("sendMail")
		}
	}
	if len(targets) > 0 && !local {
		m.add("sendFile")
	}
}

// Run after redaction on both state and activity. This is a presentation
// decision only. Each handler must still validate its own authorization.
func planRequestActions(u user, r M) {
	var menu requestMenu
	status := str(r, "status")
	pending := status == "pending"
	waiting := status == "waiting" || status == "failed"
	book := obj(r["book"])
	review := first(str(r, "category"), str(r, "format")) == "review"
	cancel := yes(r["canCancel"])
	more := func(action string, allowed bool) {
		if allowed {
			menu.More = append(menu.More, action)
		}
	}
	switch {
	case pending && yes(r["unassigned"]):
		menu.Priority = true
		if u.Admin == 1 || yes(r["managerReview"]) {
			menu.add("reject")
		}
		if number(r["user_id"]) == u.ID {
			menu.add("cancel")
		}
	case yes(r["managerReview"]) && (pending || waiting):
		menu.Priority = true
		menu.search(r)
		more("reject", pending)
		more("recover", yes(r["canRecover"]))
		more("cancelRequest", waiting && cancel)
	case yes(r["canClassify"]) && review:
		if pending {
			menu.add("reject")
		}
		menu.add("classify")
		more("cancelRequest", cancel)
	case u.Admin == 1 && yes(book["provisional"]) && (pending || waiting) && str(book, "seriesId") != "":
		menu.add("findVolume")
		more("reject", pending)
		more("cancelRequest", cancel)
		menu.More = append(menu.More, "source")
	case u.Admin == 1 && pending:
		menu.search(r)
		menu.add("reject")
	case u.Admin == 1 && waiting:
		pack := yes(r["packReview"])
		if yes(r["canPickTorrent"]) {
			if pack {
				menu.add("checkVolume")
			} else {
				menu.add("checkFiles")
			}
		}
		if yes(r["canRecover"]) {
			menu.add("recover")
			menu.More = append(menu.More, "retry")
		} else if status == "failed" {
			menu.add("retry")
		}
		if yes(r["canReselect"]) {
			menu.add("reselect")
		}
		if pack {
			menu.add("alternateSource")
		} else {
			menu.add("chooseSource")
		}
		menu.More = append(menu.More, "complete")
		more("cancelRequest", cancel)
	case cancel:
		if yes(r["canChoose"]) {
			menu.add("selectFile")
		}
		menu.add("cancel")
	}
	more("reclassify", yes(r["canClassify"]) && !review)
	if status == "done" && yes(r["canPickTorrent"]) {
		if r["phase"] == "deliveryFailed" {
			menu.add("replaceVolume")
		} else {
			menu.add("selectVolume")
		}
	}
	if status == "done" {
		menu.delivery(r)
	}
	if yes(r["canDelete"]) {
		if status == "cancelled" {
			menu.add("deleteCancelled")
		} else {
			menu.More = append(menu.More, "deleteRequest")
		}
	}
	if menu.Priority || len(menu.Main)+len(menu.More) > 0 {
		r["menu"] = menu
	}
}
