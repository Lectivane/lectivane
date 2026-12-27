import { tr } from './locale.js';
export function senderLabel(name = '', address = '') {
  const mail = address.trim() || 'exemple@test.fr';
  return name.trim() ? `"${name.trim()}" <${mail}>` : mail;
}

export function updateSender(form) {
  const { from, fromName } = form.elements;
  const pasted = from.value.match(/^\s*(?:"([^"]+)"|([^<>"]+))?\s*<([^<>\s]+@[^<>\s]+)>\s*$/);
  if (pasted) {
    fromName.value = (pasted[1] || pasted[2] || fromName.value).trim();
    from.value = pasted[3];
  }
  form.querySelector('#senderPreview').textContent = senderLabel(fromName.value, from.value);
}

export function smtpHostError(input) {
  const host = String(input ?? '').trim();
  if (!host) return tr('Indiquez le nom du serveur SMTP fourni par votre hébergeur.');
  if (host.includes('@'))
    return tr('Le serveur SMTP attend un nom d’hôte comme smtp.exemple.fr. Gardez l’adresse e-mail dans les champs Identifiant et Adresse d’expédition.');
  if (host.length > 253 || !/^[a-z0-9_-]+(?:\.[a-z0-9_-]+)*\.?$/i.test(host))
    return tr('Saisissez uniquement le nom du serveur SMTP ou son adresse IP, sans préfixe, chemin ni port.');
  return '';
}
