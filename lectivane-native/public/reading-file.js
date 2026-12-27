// Files are fetched through the same authenticated route as a download.
// Never mount an EPUB document in the live DOM or navigate to its resources.
import { tr } from './locale.js';

const MiB = 1024 ** 2;
const collator = new Intl.Collator('fr', { numeric: true, sensitivity: 'base' });
const tooLarge = () => new Error(tr('Ce fichier dépasse les limites du lecteur. Utilisez le téléchargement.'));
const unreadable = () => new Error(tr('Impossible de lire ce fichier. Vérifiez son format et sa protection.'));
const cleanText = (s) => s?.replace(/\s+/g, ' ').trim() || '';
const entryLimit = 12000;
const elements = (node, name) => Array.from(node.getElementsByTagNameNS('*', name));
const textDecoder = new TextDecoder();

async function fetchFile(item, signal, onProgress) {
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

function xml(data) {
  // Parse inert XML, without entity declarations or browser HTML loading.
  if (/<!ENTITY|<!DOCTYPE[^>]*\[|<\?xml-stylesheet/i.test(data)) throw unreadable();
  const doc = new DOMParser().parseFromString(
    data
      .replace(/<!DOCTYPE[^>]*>/gi, '')
      .replace(/&(nbsp|emsp|ensp|thinsp);/g, ' ')
      .replace(
        /&([a-zA-Z]+);/g,
        (s, key) =>
          ({
            hellip: '…',
            ldquo: '“',
            rdquo: '”',
            mdash: '—',
            ndash: '–',
            rsquo: '’',
            laquo: '«',
            raquo: '»',
            lsquo: '‘',
          })[key] || (['amp', 'gt', 'lt', 'apos', 'quot'].includes(key) ? s : ''),
      ),
    'application/xml',
  );
  if (doc.querySelector('parsererror')) throw unreadable();
  return doc;
}
function local(base, href) {
  if (!href || href.length > 2048 || /^[a-z][\w+.-]*:|^[/\\]{2}/i.test(href)) return '';
  const url = new URL(href, 'https://book.invalid/' + base);
  return url.origin === 'https://book.invalid' ? decodeURIComponent(url.pathname.slice(1)) : '';
}
async function archive(file, signal) {
  await import('./assets/reader/zip-native.min.mjs');
  const zip = globalThis.zip;
  const reader = new zip.ZipReader(new zip.BlobReader(file), { useWebWorkers: false });
  const entries = new Map();
  try {
    let count = 0;
    for await (const entry of reader.getEntriesGenerator()) {
      signal.throwIfAborted();
      if (++count > entryLimit || entry.filename.length > 2048) throw tooLarge();
      if (entry.directory) continue;
      if (entry.encrypted || entries.has(entry.filename)) throw unreadable();
      entries.set(entry.filename, entry);
    }
    async function bytes(name, max) {
      const entry = entries.get(name);
      if (!entry) throw unreadable();
      if (!Number.isSafeInteger(entry.uncompressedSize) || entry.uncompressedSize > max) throw tooLarge();
      const out = new Uint8Array(entry.uncompressedSize);
      let size = 0;
      await entry.getData(
        new WritableStream({
          write(chunk) {
            if (size + chunk.length > out.length) throw tooLarge();
            out.set(chunk, size);
            size += chunk.length;
          },
        }),
        { signal, checkSignature: true, useWebWorkers: false },
      );
      if (size !== out.length) throw unreadable();
      return out;
    }
    return { entries, bytes, close: () => reader.close() };
  } catch (e) {
    await reader.close();
    throw e;
  }
}

function novel(item) {
  const book = {
    comic: false,
    words: [],
    parts: [],
    starts: [],
    chap: [],
    title: item.title,
    author: item.author || '',
  };
  function section(name, lines, heading = '', source = '') {
    let first = true;
    for (const line of lines) {
      const text = cleanText(line.text ?? line);
      if (!text) continue;
      if (first) {
        if (book.chap.length >= 1200) throw tooLarge();
        book.starts.push(book.words.length);
        book.chap.push([(cleanText(name) || tr('Chapitre') + ' ' + (book.chap.length + 1)).slice(0, 200), heading, source]);
      }
      const words = text.split(' ');
      if (book.words.length + words.length > 500000) throw tooLarge();
      // Keep only typographic emphasis, indexed by the same words as bookmarks.
      // Never copy attributes, classes, hyperlinks or CSS supplied by the file.
      if (line.styles?.length || line.spans?.length) {
        book.emphasis ??= new Uint8Array(500000);
        let style = 0,
          span = 0,
          offset = book.words.length;
        for (const word of line.text.matchAll(/\S+/g)) {
          while (span < line.spans.length && line.spans[span].start < word.index + word[0].length) {
            const point = line.spans[span++];
            book.anchors.push({ a: offset, id: point.id });
          }
          while (style < line.styles.length && line.styles[style].end <= word.index) style++;
          if (style < line.styles.length && line.styles[style].start < word.index + word[0].length)
            book.emphasis[offset] = line.styles[style].flags;
          offset++;
        }
      }
      for (let from = 0; from < words.length; from += 250) {
        if (book.parts.length >= 30000) throw tooLarge();
        const a = book.words.length;
        book.words.push(...words.slice(from, from + 250));
        book.parts.push({ ch: book.starts.length - 1, a, z: book.words.length, first });
        first = false;
      }
    }
  }
  function finish() {
    if (!book.words.length) throw unreadable();
    book.len = book.words.length;
    return book;
  }
  return { book, section, finish };
}

function extractChapter(doc, name, section, source, book) {
  const body = elements(doc, 'body')[0];
  if (!body) return;
  const paragraphs = [];
  let pending = '',
    heading = '',
    styles = [],
    spans = [];
  function flush() {
    if (cleanText(pending)) paragraphs.push({ text: pending, styles, spans });
    pending = '';
    styles = [];
    spans = [];
  }
  function visit(node, depth, flags = 0) {
    if (depth > 100) throw tooLarge();
    if (node.nodeType === 3 || node.nodeType === 4) {
      if (flags) styles.push({ start: pending.length, end: pending.length + node.textContent.length, flags });
      pending += node.textContent;
      return;
    }
    if (node.nodeType !== 1 || node.hasAttribute('hidden') || node.getAttribute('aria-hidden') === 'true') return;
    const tag = node.localName.toLowerCase();
    if (/^(style|script|svg|iframe|form|object|video|audio|nav|template)$/.test(tag)) return;
    if (/^h[1-6]$/.test(tag) && !heading && !cleanText(pending) && !paragraphs.length) {
      heading = cleanText(node.textContent);
      return;
    }
    const block = /^(p|div|li|blockquote|section|h[1-6]|br|tr|hr|pre|figcaption)$/.test(tag);
    if (block) flush();
    // Index only anchors already present in the EPUB. Never add or rewrite one.
    if (tag === 'span' && /^kobo\.\d{1,9}\.\d{1,9}$/.test(node.id) && book.anchorCount < 100000) {
      spans.push({ start: pending.length, id: node.id });
      book.anchorCount++;
    }
    if (tag === 'strong' || tag === 'b') flags |= 1;
    if (tag === 'em' || tag === 'i') flags |= 2;
    for (const child of node.childNodes) visit(child, depth + 1, flags);
    if (block) flush();
  }
  visit(body, 0);
  flush();
  if (!paragraphs.length && heading) paragraphs.push(heading);
  section(heading || name || elements(doc, 'title')[0]?.textContent, paragraphs, paragraphs[0] === heading ? '' : heading, source);
}

async function epub(item, zip, signal) {
  if (zip.entries.has('META-INF/rights.xml')) throw unreadable();
  let budget = 24 * MiB;
  const read = async (name) => {
    const data = await zip.bytes(name, Math.min(4 * MiB, budget));
    budget -= data.length;
    return xml(textDecoder.decode(data));
  };
  const root = await read('META-INF/container.xml');
  const opf = elements(root, 'rootfile')[0]?.getAttribute('full-path');
  if (!opf) throw unreadable();
  const doc = await read(opf);
  const manifest = new Map(elements(doc, 'item').map((n) => [n.getAttribute('id'), n]));
  const spine = elements(doc, 'itemref');
  if (spine.length > 1200) throw tooLarge();
  const names = new Map();
  const toc =
    [...manifest.values()].find((n) => n.getAttribute('properties')?.split(/\s+/).includes('nav')) ||
    [...manifest.values()].find((n) => n.getAttribute('media-type') === 'application/x-dtbncx+xml');
  if (toc) {
    const path = local(opf, toc.getAttribute('href'));
    if (zip.entries.has(path)) {
      const nav = await read(path).catch(() => null);
      if (nav)
        for (const link of [...elements(nav, 'a'), ...elements(nav, 'content')]) {
          const target = local(path, link.getAttribute('href') || link.getAttribute('src'));
          if (!names.has(target))
            names.set(
              target,
              cleanText(
                link.localName === 'a' ? link.textContent : elements(link.parentElement, 'text')[0]?.textContent,
              ),
            );
        }
    }
  }
  const { book, section, finish } = novel(item);
  book.anchors = [];
  book.anchorCount = 0;
  book.language = cleanText(elements(doc, 'language')[0]?.textContent);
  for (const ref of spine) {
    signal.throwIfAborted();
    const file = manifest.get(ref.getAttribute('idref'));
    if (ref.getAttribute('linear') === 'no' || file === toc) continue;
    if (!file) throw unreadable();
    const name = local(opf, file.getAttribute('href'));
    extractChapter(await read(name), names.get(name), section, file.getAttribute('href'), book);
  }
  return finish();
}

function fixed(item, count, draw, dispose, pdf = false) {
  if (!count) throw unreadable();
  if (count > 2000) throw tooLarge();
  const starts = Array.from({ length: count }, (_, i) => i);
  return {
    title: item.title,
    author: item.author || '',
    len: count,
    starts,
    chap: starts.map((i) => [tr(pdf ? 'Page' : 'Planche') + ' ' + (i + 1)]),
    comic: true,
    pdf,
    draw,
    dispose,
  };
}
function fit(canvas, w, h) {
  if (!Number.isFinite(w + h) || w <= 0 || h <= 0) throw unreadable();
  const scale = Math.min(
    4096 / w,
    4096 / h,
    Math.sqrt(6000000 / (w * h)),
    Math.min(2, window.devicePixelRatio || 1) * Math.min(canvas.clientWidth / w, canvas.clientHeight / h),
  );
  canvas.width = Math.max(1, Math.floor(w * scale));
  canvas.height = Math.max(1, Math.floor(h * scale));
  return scale;
}
async function pdfBook(item, blob, signal) {
  const pdf = await import('./assets/reader/pdf.min.mjs');
  pdf.GlobalWorkerOptions.workerSrc = '/assets/reader/pdf.worker.min.mjs';
  const data = await blob.arrayBuffer();
  signal.throwIfAborted();
  const task = pdf.getDocument({
    data,
    isEvalSupported: false,
    useWasm: false,
    useWorkerFetch: false,
    disableFontFace: true,
    maxImageSize: 25000000,
    stopAtErrors: false,
  });
  const dispose = () => task.destroy().catch(() => {});
  signal.addEventListener('abort', dispose, { once: true });
  try {
    const doc = await task.promise;
    return fixed(
      item,
      doc.numPages,
      async (canvas, i) => {
        const page = await doc.getPage(i + 1);
        try {
          if (!canvas.isConnected) return;
          const box = page.getViewport({ scale: 1 });
          const scale = fit(canvas, box.width, box.height);
          await page.render({ canvas, viewport: page.getViewport({ scale }) }).promise;
        } finally {
          page.cleanup();
        }
      },
      null,
      true,
    );
  } catch (e) {
    await dispose();
    throw e;
  }
}
function comicBook(item, zip) {
  const images = [...zip.entries.keys()]
    .filter((s) => !/(^|\/)(\.|__MACOSX)/.test(s) && /\.(jpg|jpeg|png|webp)$/i.test(s))
    .sort(collator.compare);
  return fixed(
    item,
    images.length,
    async (canvas, i) => {
      const data = await zip.bytes(images[i], 20 * MiB);
      if (!canvas.isConnected) return;
      const bitmap = await createImageBitmap(new Blob([data]));
      try {
        fit(canvas, bitmap.width, bitmap.height);
        canvas.getContext('2d').drawImage(bitmap, 0, 0, canvas.width, canvas.height);
      } finally {
        bitmap.close();
      }
    },
    zip.close,
  );
}

export async function readBook(item, signal, onProgress) {
  const blob = await fetchFile(item, signal, onProgress);
  try {
    const head = await blob.slice(0, 10).text();
    if (head.startsWith('%PDF-')) return await pdfBook(item, blob, signal);
    if (item.ext === 'txt') {
      const { section, finish } = novel(item);
      section(item.title, (await blob.text()).split(/\r?\n/));
      return finish();
    }
    if (!head.startsWith('PK')) throw unreadable();
    const zip = await archive(blob, signal);
    try {
      if (zip.entries.has('META-INF/container.xml')) {
        if (blob.size > 64 * MiB) throw tooLarge();
        const book = await epub(item, zip, signal);
        await zip.close();
        return book;
      }
      if (item.ext === 'epub') throw unreadable();
      return comicBook(item, zip);
    } catch (e) {
      await zip.close();
      throw e;
    }
  } catch (e) {
    if (signal.aborted || e.message === tooLarge().message) throw e;
    throw unreadable();
  }
}
