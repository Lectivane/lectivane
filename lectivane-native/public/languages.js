import { tr } from './locale.js';
// Shared by the browser and the server. A storefront or an author's country is not an edition language.
export const languageNames = {
  fr: tr('Français'),
  en: tr('Anglais'),
  es: tr('Espagnol'),
  de: tr('Allemand'),
  it: tr('Italien'),
  pt: tr('Portugais'),
  nl: tr('Néerlandais'),
};
export const languages = { any: tr('Toutes les langues'), ...languageNames };
export const iso3 = { fr: 'fre', en: 'eng', es: 'spa', de: 'ger', it: 'ita', pt: 'por', nl: 'dut' };
const aliases = {
  fr: ['fre', 'fra', 'francais', 'francaise', 'french', 'vf', 'vff'],
  en: ['eng', 'english', 'anglais', 'anglaise'],
  es: ['spa', 'spanish', 'espagnol', 'espanol'],
  de: ['ger', 'deu', 'german', 'deutsch', 'allemand'],
  it: ['ita', 'italian', 'italien', 'italiano'],
  pt: ['por', 'portuguese', 'portugais', 'portugues'],
  nl: ['dut', 'nld', 'dutch', 'neerlandais', 'nederlands'],
};
const codes = new Map(
  Object.entries(aliases).flatMap(([code, names]) => [code, ...names].map((name) => [name, code]))
);
export function languageCode(value) {
  const values = Array.isArray(value) ? value : String(value ?? '').split(/[,;/+]/);
  const keys = new Set(
    values.map((raw) => {
      const normalized = String(raw).trim().normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
      return codes.get(normalized.replace(/^([a-z]{2,3})[-_][a-z]{2}$/, '$1'));
    })
  );
  return keys.size === 1 ? [...keys][0] || '' : '';
}

export function inLanguage(b, lang) {
  if (!lang || lang === 'any') return b;
  const formats = b.formats.filter((f) => languageCode(b[f + 'Edition']?.language || b.language) === lang);
  if (!formats.length) return;
  return { ...b, formats, preferred: formats.includes(b.preferred) ? b.preferred : formats[0] };
}
