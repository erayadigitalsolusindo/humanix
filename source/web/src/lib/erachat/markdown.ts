// COPIED from EraChat (web/src/lib) by web/scripts/share-core.ts. Change it there, not here.
import DOMPurify from 'dompurify';
import hljs from 'highlight.js/lib/core';
import css from 'highlight.js/lib/languages/css';
import go from 'highlight.js/lib/languages/go';
import javascript from 'highlight.js/lib/languages/javascript';
import rust from 'highlight.js/lib/languages/rust';
import xml from 'highlight.js/lib/languages/xml';
import { Marked, Renderer } from 'marked';
import { MENTION } from './mention';

// GitHub-flavoured markdown (tables, task lists, nested lists, strikethrough, autolinks, fenced code).
// Two layers: raw HTML outside the TAGS list is turned into text, then everything goes through DOMPurify before {@html}.
// Deliberate limits: images are shown as links (a remote <img> in a chat leaks the reader's IP to the
// sender) and only http(s)/mailto links survive.

// xml (alias html) highlights embedded <script>/<style> with javascript and css. Aliases (js, rs, golang) come with the languages.
Object.entries({ javascript, go, xml, css, rust }).forEach(([name, lang]) => hljs.registerLanguage(name, lang));

const TAGS = ['a', 'b', 'strong', 'i', 'em', 'u', 's', 'del', 'ins', 'mark', 'small', 'sub', 'sup', 'kbd', 'code', 'pre', 'p', 'br', 'hr', 'span', 'div',
  'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'ul', 'ol', 'li', 'blockquote', 'cite', 'table', 'thead', 'tbody', 'tr', 'th', 'td', 'details', 'summary'];
const OTHER_TAG = new RegExp(`<(?!/?(?:${TAGS.join('|')})(?:\\s|/?>))`, 'gi');

// Inline CSS a sender may use. Nothing that can position over the app, load a URL, or grow without bound
// (no em/%: nested elements would multiply them).
const COLOR = String.raw`(?:[a-z]+|#[\da-f]{3,8}|(?:rgb|hsl)a?\([\d\s.,%/-]+\))`;
const PX = String.raw`(?:[12]?\d|3[0-2])(?:px)?`;
const STYLES: Record<string, RegExp> = Object.fromEntries(Object.entries({
  color: COLOR,
  'background-color': COLOR,
  'font-size': String.raw`(?:[89]|[1-3]\d)px|(?:x{1,2}-)?(?:small|large)|medium`,
  'font-weight': String.raw`bold|normal|[1-9]00`,
  'font-style': 'italic|normal',
  'text-decoration-line': 'none|(?:(?:underline|line-through|overline) ?)+',
  'text-align': 'left|right|center|justify',
  padding: `${PX}(?: ${PX}){0,3}`,
  border: `[0-8]px (?:solid|dashed|dotted|double)(?: ${COLOR})?`,
  'border-radius': PX,
}).map(([prop, re]) => [prop, new RegExp(`^(?:${re})$`, 'i')]));

const escapeHtml = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

const marked = new Marked({
  gfm: true,
  breaks: true, // chat: a single newline is a line break
  renderer: {
    // Second check on the scheme, independent of DOMPurify: anything but http(s)/mailto is plain text.
    link({ href, tokens }) {
      const t = this.parser.parseInline(tokens);
      return /^(?:https?|mailto):/i.test(href) ? `<a href="${href}">${t}</a>` : t;
    },
    // A quote made with "Kutip" (mdedit insertQuote) starts with "**Name menulis:**": show the name as its header.
    blockquote({ tokens }) {
      const body = this.parser.parse(tokens).replace(/^<p><strong>(.*?) menulis:<\/strong>(<br>|<\/p>)/, (_, name, end) => `<cite>${name}</cite>\n${end === '<br>' ? '<p>' : ''}`);
      return `<blockquote>\n${body}</blockquote>\n`;
    },
    text(token) {
      if ('tokens' in token && token.tokens) return false; // a block: its parts come here one by one
      return Renderer.prototype.text.call(this, token).replace(MENTION, '$1<span class="mention">@$2</span>');
    },
    image: ({ href, text }) => `<a href="${href}">${text || href}</a>`,
    // Basic HTML passes on to DOMPurify; any other tag is shown as text.
    html: ({ text }) => text.replace(OTHER_TAG, '&lt;'),
    // Code in a known language gets colour spans; it is always text, never run.
    code({ text, lang }) {
      const language = lang?.split(/\s/)[0] ?? '';
      return `<pre><code>${hljs.getLanguage(language) ? hljs.highlight(text, { language, ignoreIllegals: true }).value : escapeHtml(text)}</code></pre>\n`;
    },
  },
});

const allowedCss = (style: CSSStyleDeclaration) => Object.keys(STYLES).map((p) => [p, style.getPropertyValue(p)]).filter(([p, v]) => STYLES[p].test(v)).map(([p, v]) => `${p}: ${v}`).join('; ');

/** The part of someone's own CSS declarations that is safe to put in a style attribute. */
export function safeStyle(css: string): string {
  const { style } = document.createElement('i');
  style.cssText = css;
  return allowedCss(style);
}

DOMPurify.addHook('afterSanitizeAttributes', (n) => {
  // Only our own classes for colours and tags: any other class would let a message wear the app's styles (full-screen overlay, fake buttons).
  const cls = [...n.classList].filter((c) => c.startsWith('hljs-') || c === 'mention');
  if (cls.length) n.setAttribute('class', cls.join(' ')); else n.removeAttribute('class');
  if (n.hasAttribute('style')) {
    const css = allowedCss((n as HTMLElement).style);
    if (css) n.setAttribute('style', css); else n.removeAttribute('style');
  }
  // A hand-written <a> skips the link renderer, so the scheme is checked here too.
  if (n.tagName === 'A' && !/^(?:https?|mailto):/i.test(n.getAttribute('href') ?? '')) n.removeAttribute('href');
  if (n.tagName === 'A') { n.setAttribute('target', '_blank'); n.setAttribute('rel', 'noopener noreferrer nofollow'); }
  // keep marked's read-only task-list checkboxes, drop any other <input> a sender writes by hand
  if (n.tagName === 'INPUT') {
    if (n.getAttribute('type') !== 'checkbox') n.remove(); else n.setAttribute('disabled', '');
  }
});

/** The same message as one line of plain text, without markdown marks (previews and quotes). */
export function plainText(src: string): string {
  const { body } = new DOMParser().parseFromString(renderMarkdown(src), 'text/html');
  const line = () => (body.textContent ?? '').replace(/\s+/g, ' ').trim();
  const all = line();
  body.querySelectorAll('blockquote > cite').forEach((c) => c.parentElement?.remove()); // the answer says more than what it quotes
  return line() || all;
}

export function renderMarkdown(src: string): string {
  return DOMPurify.sanitize(marked.parse(src, { async: false }), {
    // (a custom ALLOWED_URI_REGEXP would also strip type="checkbox"/align; the hook above already limits schemes)
    ALLOWED_TAGS: [...TAGS, 'input'],
    ALLOWED_ATTR: ['href', 'style', 'class', 'align', 'start', 'colspan', 'rowspan', 'open', 'type', 'checked', 'disabled'],
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
  });
}

/** The web addresses a message links to (sanitised: http or https only). */
export function links(src: string): string[] {
  if (!/https?:|www\./i.test(src)) return [];
  const { body } = new DOMParser().parseFromString(renderMarkdown(src), 'text/html');
  return [...new Set([...body.querySelectorAll('a')].map((a) => a.getAttribute('href') ?? '').filter((h) => /^https?:/i.test(h)))];
}
