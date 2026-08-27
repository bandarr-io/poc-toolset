/** Requirement prose: stored as a small HTML allowlist in the existing text
 *  columns. Legacy rows are plain text with `[label](url)` and bare http(s)
 *  URLs; those still load, and the next save upgrades them. javascript: and
 *  data: are dropped, never rendered. */

export type ProsePart = { text: string; href?: string };

const ALLOWED = new Set(["P", "BR", "STRONG", "B", "EM", "I", "U", "S", "A", "UL", "OL", "LI"]);
const DROP = new Set([
  "SCRIPT", "STYLE", "IFRAME", "OBJECT", "EMBED", "FORM", "INPUT", "TEXTAREA",
  "BUTTON", "IMG", "SVG", "VIDEO", "AUDIO", "LINK", "META", "BASE", "NOSCRIPT",
]);

export function looksLikeHTML(s: string): boolean {
  return /<(p|br|div|strong|em|b|i|u|s|a|ul|ol|li|span|h[1-6])\b/i.test(s);
}

export function safeHref(raw: string): string | null {
  const t = raw.trim();
  try {
    const u = new URL(t);
    if (u.protocol === "http:" || u.protocol === "https:" || u.protocol === "mailto:") {
      return u.href;
    }
  } catch {
    /* not a URL */
  }
  return null;
}

export function normalizeHref(raw: string): string | null {
  const t = raw.trim();
  if (!t) return null;
  if (t.toLowerCase().startsWith("mailto:")) return safeHref(t);
  return safeHref(t) ?? safeHref("https://" + t);
}

function canStartURL(s: string, i: number): boolean {
  if (i === 0) return true;
  const c = s.charCodeAt(i - 1);
  return c === 32 || c === 9 || c === 10 || c === 40 || c === 60; // space tab nl ( <
}

function mdLinkAt(s: string, i: number): { part: ProsePart; len: number } | null {
  if (s[i] !== "[") return null;
  const rb = s.indexOf("]", i + 1);
  if (rb < 0 || rb === i + 1) return null;
  if (s[rb + 1] !== "(") return null;
  const re = s.indexOf(")", rb + 2);
  if (re < 0) return null;
  const text = s.slice(i + 1, rb);
  const href = safeHref(s.slice(rb + 2, re));
  if (!href) return null;
  return { part: { text, href }, len: re + 1 - i };
}

function bareURLAt(s: string, i: number): { part: ProsePart; len: number } | null {
  if (!canStartURL(s, i)) return null;
  if (!s.startsWith("https://", i) && !s.startsWith("http://", i)) return null;
  let end = i;
  while (end < s.length && !/[\s<>[\]()]/.test(s[end])) end++;
  let url = s.slice(i, end);
  while (/[.,;:!?]$/.test(url)) url = url.slice(0, -1);
  const href = safeHref(url);
  if (!href) return null;
  return { part: { text: url, href }, len: url.length };
}

export function splitProse(s: string): ProsePart[] {
  const out: ProsePart[] = [];
  let i = 0;
  while (i < s.length) {
    const md = mdLinkAt(s, i);
    if (md) { out.push(md.part); i += md.len; continue; }
    const bare = bareURLAt(s, i);
    if (bare) { out.push(bare.part); i += bare.len; continue; }
    let j = i + 1;
    while (j < s.length && s[j] !== "[" && !s.startsWith("http", j)) j++;
    out.push({ text: s.slice(i, j) });
    i = j;
  }
  return mergeText(out);
}

function mergeText(parts: ProsePart[]): ProsePart[] {
  const out: ProsePart[] = [];
  for (const p of parts) {
    const last = out[out.length - 1];
    if (last && !last.href && !p.href) last.text += p.text;
    else out.push({ ...p });
  }
  return out;
}

function escapeHTML(s: string): string {
  return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

function escapeAttr(s: string): string {
  return escapeHTML(s).replace(/"/g, "&quot;");
}

function isEmptyHTML(s: string): boolean {
  return s.replace(/<br\s*\/?>/gi, "").replace(/<\/?p>/gi, "").replace(/&nbsp;/gi, " ").trim() === "";
}

function clean(parent: Element) {
  for (const node of [...parent.childNodes]) {
    if (node.nodeType === Node.COMMENT_NODE) {
      node.remove();
      continue;
    }
    if (node.nodeType === Node.TEXT_NODE) continue;
    if (!(node instanceof Element)) {
      node.remove();
      continue;
    }
    clean(node);
    const tag = node.tagName;
    if (DROP.has(tag)) {
      node.remove();
      continue;
    }
    if (!ALLOWED.has(tag)) {
      while (node.firstChild) parent.insertBefore(node.firstChild, node);
      node.remove();
      continue;
    }
    if (tag === "A") {
      const href = normalizeHref(node.getAttribute("href") || "");
      [...node.attributes].forEach((a) => node.removeAttribute(a.name));
      if (!href) {
        while (node.firstChild) parent.insertBefore(node.firstChild, node);
        node.remove();
        continue;
      }
      node.setAttribute("href", href);
      node.setAttribute("target", "_blank");
      node.setAttribute("rel", "noopener noreferrer");
      continue;
    }
    [...node.attributes].forEach((a) => node.removeAttribute(a.name));
  }
}

export function sanitizeHTML(html: string): string {
  const t = html.trim();
  if (!t) return "";
  const doc = new DOMParser().parseFromString(t, "text/html");
  clean(doc.body);
  const out = doc.body.innerHTML.trim();
  if (isEmptyHTML(out)) return "";
  return out;
}

/** TipTap document for a stored value: HTML as-is (sanitized), or legacy
 *  markdown/plain text wrapped in a paragraph with links turned into <a>. */
export function toEditorHTML(value: string): string {
  if (!value.trim()) return "";
  if (looksLikeHTML(value)) return sanitizeHTML(value);
  const inner = splitProse(value).map((part) => {
    const text = escapeHTML(part.text).replace(/\n/g, "<br>");
    if (part.href) {
      return `<a href="${escapeAttr(part.href)}" target="_blank" rel="noopener noreferrer">${text}</a>`;
    }
    return text;
  }).join("");
  return `<p>${inner}</p>`;
}

export function persistHTML(html: string, empty: boolean): string {
  if (empty) return "";
  return sanitizeHTML(html);
}
