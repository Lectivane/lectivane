import { tr } from './locale.js';

// The opaque state is bound to an HttpOnly cookie and a server-side flow.
// Only the fixed return page is shared with Plex. Stay in the same tab.
const key = 'lectivane-plex-return';
export function leaveForPlex(result, path, withdrawal = '') {
  const url = new URL(result.url);
  if (url.origin !== 'https://app.plex.tv' || url.pathname !== '/auth' || !url.hash.startsWith('#?')) {
    throw new Error(tr('Connexion impossible. Réessayez.'));
  }
  const params = new URLSearchParams(url.hash.slice(2));
  params.set('forwardUrl', location.origin + path + '?plex=1');
  url.hash = '?' + params.toString();
  try {
    sessionStorage.setItem(key, JSON.stringify({state: result.state, withdrawal}));
  } catch {
    throw new Error(tr('Autorisez le stockage de session dans ce navigateur pour revenir de Plex.'));
  }
  location.assign(url.href);
}

export function returnFromPlex() {
  if (location.search !== '?plex=1') return null;
  history.replaceState(null, '', location.pathname);
  try {
    const saved = sessionStorage.getItem(key);
    sessionStorage.removeItem(key);
    const flow = JSON.parse(saved);
    if (/^[a-f0-9]{64}$/.test(flow?.state)) return flow;
  } catch { /* Missing or disabled storage. No authentication is attempted. */ }
  return {state: ''};
}
