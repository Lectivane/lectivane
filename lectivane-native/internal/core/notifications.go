package core

// Activity refreshes can replace requests without replacing the rest of the
// page. Both counts must use the same per-account read marker.
type activityCount struct {
	Seen   int64 `json:"seen"`
	Latest int64 `json:"latest"`
	Unread int   `json:"unread"`
}

func (activity *activityCount) add(at int64) {
	activity.Latest = max(activity.Latest, at)
	if at > activity.Seen {
		activity.Unread++
	}
}

func requestActivity(requests []M, seen int64) activityCount {
	count := activityCount{Seen: seen}
	for _, request := range requests {
		at := number(request["updated"])
		if latest, ok := request["latestImport"].(int); ok {
			imports, _ := request["imports"].([]M)
			if latest >= 0 && latest < len(imports) {
				at = number(imports[latest]["updated"])
			}
		}
		count.add(at)
	}
	return count
}

// An archive or a muted import must not advance "mark all as read".
func inboxActivity(issues, deliveries []M, seen int64) activityCount {
	count := activityCount{Seen: seen}
	for _, issue := range issues {
		if number(issue["purgeAt"]) == 0 {
			count.add(number(issue["updated"]))
		}
	}
	for _, item := range deliveries {
		if yes(item["notify"]) {
			count.add(number(item["updated"]))
		}
	}
	return count
}
