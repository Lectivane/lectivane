import { uiLocale } from './locale.js';
import { bytes } from './ui.js';

// Keep number and file size formatting local to the reader's browser.
export function showFileSizes(root) {
  for (const el of root.querySelectorAll('[data-file-bytes]'))
    el.textContent = bytes(Number(el.dataset.fileBytes)) || '0 o';
}

export function showCoverCache(modal,openDialog,title,html) {
  openDialog(title,html);
  showFileSizes(modal);
  for (const el of modal.querySelectorAll('[data-cover-count]'))
    el.textContent = Number(el.dataset.coverCount).toLocaleString(uiLocale);
}
