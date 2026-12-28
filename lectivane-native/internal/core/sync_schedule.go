package core

import (
	"context"
	"time"
)

// Zero disables periodic runs only. Manual and post-delivery reads still work.
const defaultSyncMinutes int64 = 60

func syncMinutes(value any) (int64, error) {
	n := number(value)
	if text(value) != text(n) || n != 0 && (n < 5 || n > 7*24*60) {
		return 0, bad("Choisissez entre 5 et 10 080 minutes ou le mode manuel.")
	}
	return n, nil
}

// The worker and the administration view share this calculation. A missing
// baseline means the first run is due now, including after a restart.
func syncDeadline(row M) int64 {
	minutes := number(row["sync_minutes"])
	if minutes == 0 || yes(row["refresh_series"]) {
		return 0
	}
	last := max(number(row["synced"]), number(row["sync_failed"]))
	if last == 0 {
		return 0
	}
	return last + minutes*time.Minute.Milliseconds()
}

// The schedule is a service column, separate from credentials. A zero
// interval disables polling and must not be replaced by a deployment default.
func (a *App) configuredInterval(row M) int64 {
	if row["sync_minutes"] == nil {
		return a.cfg.Defaults.initialSyncMinutes()
	}
	return number(row["sync_minutes"])
}

func (a *App) syncStatus(id string, row, cfg M) M {
	minutes := a.configuredInterval(row)
	cfg["syncMinutes"] = minutes
	status := M{"nextSync": nil, "syncing": false}
	if !enabled(cfg, id) {
		return status
	}
	_, busy := a.synchronizing.Load(id)
	status["syncing"] = busy
	status["syncOffline"] = a.cfg.Offline
	if !busy && minutes > 0 && !a.cfg.Offline {
		status["nextSync"] = max(now(), syncDeadline(row))
	}
	return status
}

// The timer sleeps until the earliest due library. Reschedule immediately on
// edits and manual or post-import runs, without polling every transfer tick.
func (a *App) replanSync() {
	select {
	case a.syncChanged <- struct{}{}:
	default:
	}
}

func (a *App) watchLibraries() {
	for a.ctx.Err() == nil {
		delay := a.planLibraries(a.ctx, now())
		timer := time.NewTimer(delay)
		select {
		case <-a.ctx.Done():
			timer.Stop()
			return
		case <-a.syncChanged:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (a *App) planLibraries(ctx context.Context, at int64) time.Duration {
	// Recheck the wall clock periodically for sleep/resume and clock changes.
	delay := time.Minute
	rows, err := a.query(ctx, `SELECT id, synced, sync_failed, sync_minutes, refresh_series,
   json_extract(config,'$.enabled') AS enabled FROM services WHERE sync_minutes > 0`)
	if err != nil {
		return delay
	}
	for _, row := range rows {
		id := str(row, "id")
		if !libraryID(id) || !yes(row["enabled"]) {
			continue
		}
		if left := syncDeadline(row) - at; left > 0 {
			if left < delay.Milliseconds() {
				delay = time.Duration(left) * time.Millisecond
			}
			continue
		}
		if _, busy := a.synchronizing.Load(id); busy {
			continue
		}
		a.job("sync:"+id, func(ctx context.Context) { _, _ = a.readInventory(ctx, id, true) })
	}
	return delay
}
