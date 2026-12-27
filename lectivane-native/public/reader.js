import { localize, tr } from './locale.js';
import {field,select,esc,icon} from './ui.js';

export function kindleAddress(address) {
  return /@(?:[\w.-]+\.)?kindle\.com$|@kindle\.cn$/i.test(address||'');
}

export function canMailLink(mail,recipient=mail) {
  return !!(mail?.links && recipient?.address && recipient.address!==recipient.device && !kindleAddress(recipient.address));
}

export function deviceWarning(address,ext,size) {
  if (!kindleAddress(address)) return '';
  if (ext && !['original','epub','pdf','txt'].includes(ext.toLowerCase()))
    return tr('Ce format est incompatible avec Kindle. Choisissez un EPUB, PDF ou TXT.');
  if (Number(size)>50000000) return tr('La pièce jointe dépasse les 50 Mo autorisés par e-mail sur Kindle.');
  return '';
}

export function addressFields(mail={}) {
  return localize`${field('address',tr('Adresse e-mail personnelle'),'email',mail.address||'','autocomplete="email" maxlength="254" placeholder="lecteur@exemple.fr"')}
  <div class="deviceField">
  ${field('device',tr('Adresse de la liseuse (facultative)'),'email',mail.device||'','autocomplete="off" maxlength="254" placeholder="ma-liseuse@kindle.com"')}
  <details class="deviceHelp"><summary>${icon('CircleHelp',14)} ${tr('Configurer ma Kindle')}</summary>
   <div>
   <small>Sur la liseuse, seul le livre est joint à un message simple. Les messages du compte restent sur l’adresse personnelle.</small>
   <p>Dans les préférences Amazon, ouvrez les paramètres des documents personnels et copiez l’adresse Envoyer vers Kindle.</p>
   <p>Ajoutez ${mail.sender?`<strong>${esc(mail.sender)}</strong>`:tr('l’adresse d’expédition de Lectivane')} à la liste des expéditeurs autorisés.</p>
   <small>EPUB, PDF ou TXT sans protection. Limite de 50 Mo, sous réserve de la limite du serveur de messagerie.
   <a target="_blank" rel="noopener noreferrer" href="https://www.amazon.fr/mycd">Préférences Amazon</a></small>
   </div>
  </details></div>`;
}

export function deliveryAddresses(mail,format,ext,size) {
  const options={};
  if (mail?.address) options[mail.address]=tr('Boîte mail · ')+mail.address;
  if (mail?.device && format==='book' && !deviceWarning(mail.device,ext,size))
    options[mail.device]='Liseuse · '+mail.device;
  return options;
}

export function destinationField(options,name) {
  const keys=Object.keys(options);
  if (!keys.length) return '';
  if (keys.length>1) return select(name,tr('Destination'),options,keys[0]);
  return `<input type="hidden" name="${esc(name)}" value="${esc(keys[0])}"><small>${esc(options[keys[0]])}</small>`;
}
