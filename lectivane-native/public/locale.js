// UI language belongs to the account, independently of the edition filter.
// Keep the language picker readable even after selecting an unfamiliar language.
export const localeNames = Object.freeze({ fr: 'Français', en: 'English', it: 'Italiano', es: 'Español', pt: 'Português' });
const language = globalThis.document?.documentElement?.lang;
export const interfaceLanguage = Object.hasOwn(localeNames, language) ? language : 'fr';
export const uiLocale = { fr: 'fr-FR', en: 'en-GB', es: 'es-ES', it: 'it-IT', pt: 'pt-PT' }[interfaceLanguage];

async function loadMessages() {
  if (interfaceLanguage === 'fr') return {};
  try {
    const response = await fetch('/locales/' + interfaceLanguage + '.json');
    if (response.ok) return await response.json();
  } catch {
    // A missing catalogue must never prevent access to the application.
  }
  return {};
}
const messages = await loadMessages();

export function tr(source) {
  if (typeof source !== 'string' || interfaceLanguage === 'fr') return source;
  const key = source.trim();
  if (!key || !Object.hasOwn(messages, key)) return source;
  return source.replace(key, () => messages[key]);
}

// Translate only literal text and accessible labels in templates. Interpolated
// values (book metadata, account names, HTML, etc.) never enter the dictionary.
function translateLiteral(part) {
  if (interfaceLanguage === 'fr') return part;
  return part.replace(/(?:^|>)([^<>]*)(?=<|$)|(?:aria-label|alt|placeholder|title|aria-description)="([^"<>]+)"/g,
    (match, content, attribute) => {
      const key = content ?? attribute;
      const label = tr(key);
      if (label === key) return match;
      const safe = label.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;');
      return match.replace(key, () => safe);
    });
}

const cache = new WeakMap();
export function localize(literals, ...values) {
  if (typeof literals === 'string') return translateLiteral(literals);
  let translated = cache.get(literals);
  if (!translated) {
    translated = literals.map(translateLiteral);
    cache.set(literals, translated);
  }
  let result = translated[0];
  for (let i=0; i<values.length; i++) result += values[i] + translated[i+1];
  return result;
}

export function localizeServices(services) {
  if (!services || interfaceLanguage === 'fr') return;
  for (const service of services) {
    service.help = tr(service.help);
    service.problem = tr(service.problem);
    for (const field of service.fields || []) field[1] = tr(field[1]);
  }
}
