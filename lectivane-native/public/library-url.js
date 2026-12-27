// An explicit protocol is authoritative. Never retry HTTPS over HTTP.
export function completeLibraryURL(raw) {
  const value = String(raw ?? '').trim();
  if (!value || /^[a-z][a-z0-9+.-]*:\/\//i.test(value)) return value;
  const address = value.replace(/^\/\//, '');
  if (!address || /^[\\/?#]/.test(address) || /[\\@]/.test(address.split('/')[0])) return value;
  let parsed;
  try {
    parsed = new URL('http://' + address);
  } catch {
    return value;
  }
  const host = parsed.hostname.replace(/\.$/, '');
  const local = host.startsWith('[')
    ? /^\[(?:::1\]|f[cd][\da-f]{2}:|fe[89ab][\da-f]:)/i.test(host)
    : !host.includes('.') ||
      /\.(?:localhost|local|lan|internal|home\.arpa)$/.test(host) ||
      /^(?:127\.|10\.|192\.168\.|172\.(?:1[6-9]|2\d|3[01])\.|169\.254\.)/.test(host);
  return (local && parsed.port !== '443' ? 'http://' : 'https://') + address;
}
