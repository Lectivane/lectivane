// A burst has one deadline. A full update takes precedence over activity,
// even when more progress events keep arriving on a slow connection.
export function followChanges(source, { online, refresh, activity, onActivity, fullActivity, sync, report }) {
  let timer, full = false, disposed = false, revision = 0;
  function cancel() {
    clearTimeout(timer);
    timer = undefined;
    full = false;
    revision++;
  }
  async function flush() {
    const all = full;
    cancel();
    const id = revision;
    try {
      if (all || fullActivity()) await refresh();
      else {
        const result = await activity();
        if (revision === id) onActivity(result);
      }
    } catch (error) {
      if (!disposed && revision === id) report(error);
    }
  }
  function queue(all) {
    if (disposed) return;
    full ||= all;
    if (timer === undefined) timer = setTimeout(flush, 150);
  }
  function reload() {
    if (disposed) return;
    full = true;
    void flush();
  }
  source.onopen = () => {
    if (disposed) return;
    online(true);
    reload();
  };
  source.onerror = () => {
    if (disposed) return;
    online(false);
    if (source.readyState === source.CLOSED) reload();
  };
  source.addEventListener('refresh', () => queue(true));
  source.addEventListener('activity', () => queue(false));
  source.addEventListener('sync', () => { if (sync()) queue(true); });
  source.addEventListener('logout', reload);
  return {
    invalidate() { revision++; },
    close() {
      disposed = true;
      cancel();
      source.close();
    },
  };
}
