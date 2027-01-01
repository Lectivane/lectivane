import { tr } from './locale.js';

// An intermediary may refuse a request with an empty body or an HTML page.
// Preserve the HTTP status for the caller's session and permission handling.
export async function readReply(response) {
  let data;
  try {
    data = await response.json();
  } catch (error) {
    if (error.name === 'AbortError') throw error;
  }
  if (response.ok ? data && typeof data === 'object' : typeof data?.error === 'string' && data.error.trim()) return data;

  const reason = response.status === 403
    ? tr('Accès refusé. Vérifiez vos droits ou les règles du proxy.')
    : tr('Réponse vide ou illisible. Vérifiez la connexion au serveur.');
  const message = 'HTTP ' + response.status + ' · ' + reason;
  if (!response.ok) return { error: message };
  throw Object.assign(new Error(message), { status: response.status });
}
