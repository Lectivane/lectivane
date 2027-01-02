// Browser transport. The mobile app supplies a local adapter with the same exports.
import { tr } from './locale.js';

const MiB = 1024 ** 2;
export const maxEpubBytes = 64 * MiB;
export const tooLarge = () => new Error(tr('Ce fichier dépasse les limites du lecteur. Utilisez le téléchargement.'));
export const archiveReader = (zip, file) => new zip.BlobReader(file);
// PDF and text are decoded by the common reader from a bounded Blob.
export const sourcePDF = () => null;
export const sourceText = () => null;

export async function fetchFile(item, signal, onProgress) {
  const max = ['epub', 'txt'].includes(item.ext) ? (item.ext === 'txt' ? 8 : 64) * MiB : 256 * MiB;
  if (item.bytes > max) throw tooLarge();
  const res = await fetch('/api/library/file?' + new URLSearchParams(item.params), {
    signal,
    cache: 'no-store',
    redirect: 'error',
  });
  if (!res.ok) throw new Error(tr('Ce fichier n’est plus disponible pour votre compte.'));
  const length = Number(res.headers.get('Content-Length')) || item.bytes;
  const source = res.body.getReader(),
    chunks = [];
  let size = 0;
  try {
    if (length > max) throw tooLarge();
    for (;;) {
      const { done, value } = await source.read();
      if (done) break;
      size += value.length;
      if (size > max) throw tooLarge();
      chunks.push(value);
      if (length) onProgress(Math.min(100, Math.round((100 * size) / length)));
    }
  } finally {
    await source.cancel().catch(() => {});
  }
  return new Blob(chunks);
}
