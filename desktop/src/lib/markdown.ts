// A small markdown reader for the answer of an agent (docs/desk-protocol.md,
// "Answer"). It turns text into a tree of plain data; it never produces HTML.
// The view draws the tree with Svelte elements, so every character is escaped
// by construction and raw HTML in the text stays literal text.
//
// Supported: headings, paragraphs, bullet and numbered lists (nested), fenced
// code, quotes, rules, simple tables; inline code, bold, italic, strike, links
// (text only) and images (the alt text). Not supported on purpose: raw HTML,
// footnotes, reference links, setext headings (a line of dashes is a rule).
//
// Limits keep a hostile or huge answer cheap to read: the input is cut at
// MAX_INPUT characters, nesting stops at MAX_DEPTH and inline markers that
// cannot close are looked for once, not once per marker.

export type Inline =
  | { t: 'text'; text: string }
  | { t: 'code'; text: string }
  | { t: 'strong'; children: Inline[] }
  | { t: 'em'; children: Inline[] }
  | { t: 'del'; children: Inline[] }
  /** Shown as text, never a live link. `href` is set only for http(s) and mailto. */
  | { t: 'link'; href: string; children: Inline[] }
  | { t: 'br' };

export type Align = 'left' | 'center' | 'right' | null;

export type Block =
  | { t: 'heading'; level: number; inline: Inline[] }
  | { t: 'p'; inline: Inline[] }
  | { t: 'list'; ordered: boolean; start: number; items: Block[][] }
  | { t: 'code'; lang: string; text: string; closed: boolean }
  | { t: 'quote'; blocks: Block[] }
  | { t: 'hr' }
  | { t: 'table'; align: Align[]; head: Inline[][]; rows: Inline[][][] };

export const MAX_INPUT = 100_000;
const MAX_LABEL = 500;
const MAX_DEST = 1000;
const MAX_DEPTH = 6;
/** Table cells one answer may produce. A table padded to its header's width would otherwise turn a few KB into millions. */
export const MAX_CELLS = 5000;
let cellBudget = MAX_CELLS;

/** Reads markdown into blocks. Never throws. `cut` tells whether the input was shortened. */
export function parseMarkdown(src: string): { blocks: Block[]; cut: boolean } {
  const cut = src.length > MAX_INPUT;
  const text = cut ? src.slice(0, MAX_INPUT) : src;
  const lines = text.split(/\r\n|\r|\n/).map(expandTabs);
  cellBudget = MAX_CELLS;
  return { blocks: parseBlocks(lines, 0), cut };
}

function expandTabs(line: string): string {
  if (!line.includes('\t')) return line;
  let i = 0;
  let lead = '';
  while (i < line.length && (line[i] === ' ' || line[i] === '\t')) {
    lead += line[i] === '\t' ? '    ' : ' ';
    i++;
  }
  return lead + line.slice(i);
}

// ---- blocks ----

// Fences and headings are read by hand: a regex with a lazy part can take quadratic time on a long line.
function fenceOpen(line: string): { mark: string; lang: string } | null {
  const ind = indentOf(line);
  if (ind > 3 || (line[ind] !== '`' && line[ind] !== '~')) return null;
  let e = ind;
  while (line[e] === line[ind]) e++;
  if (e - ind < 3) return null;
  const rest = line.slice(e);
  if (line[ind] === '`' && rest.includes('`')) return null;
  return { mark: line.slice(ind, e), lang: rest.trim().split(/\s/)[0] };
}

function headingOf(line: string): { level: number; text: string } | null {
  const ind = indentOf(line);
  if (ind > 3 || line[ind] !== '#') return null;
  let e = ind;
  while (line[e] === '#') e++;
  const level = e - ind;
  if (level > 6 || (e < line.length && line[e] !== ' ')) return null;
  let text = line.slice(e).trim();
  // A closing run of # is part of the heading's markup when a space comes before it.
  let k = text.length;
  while (k > 0 && text[k - 1] === '#') k--;
  if (k < text.length && (k === 0 || text[k - 1] === ' ')) text = text.slice(0, k).trimEnd();
  return { level, text };
}

const HR = /^ {0,3}([-*_])(?:[ ]*\1){2,}[ ]*$/;
const QUOTE = /^ {0,3}>[ ]?(.*)$/;
const LIST = /^( {0,3})([-*+]|\d{1,9}[.)])(?:( +)(.*)|$)/;
const isSepRow = (line: string) => line.includes('|') && line.includes('-') && splitRow(line).every((c) => /^:?-+:?$/.test(c));

const blank = (l: string) => l.trim() === '';

function parseBlocks(lines: string[], depth: number): Block[] {
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (blank(line)) {
      i++;
      continue;
    }
    // Past the depth limit nothing opens a new container: the text is kept as a paragraph.
    const nest = depth < MAX_DEPTH;

    const f = fenceOpen(line);
    if (f) {
      const mark = f.mark;
      const body: string[] = [];
      const indent = line.length - line.trimStart().length;
      i++;
      let closed = false;
      while (i < lines.length) {
        const m = fenceOpen(lines[i]);
        if (m && m.mark[0] === mark[0] && m.mark.length >= mark.length && m.lang === '' && lines[i].trim() === m.mark) {
          closed = true;
          i++;
          break;
        }
        body.push(stripIndent(lines[i], indent));
        i++;
      }
      out.push({ t: 'code', lang: f.lang, text: body.join('\n'), closed });
      continue;
    }

    const h = headingOf(line);
    if (h) {
      out.push({ t: 'heading', level: h.level, inline: parseInline(h.text) });
      i++;
      continue;
    }

    if (HR.test(line)) {
      out.push({ t: 'hr' });
      i++;
      continue;
    }

    if (nest && QUOTE.test(line)) {
      const inner: string[] = [];
      while (i < lines.length) {
        const q = QUOTE.exec(lines[i]);
        if (q) inner.push(q[1]);
        // A line without ">" right after a quote line continues its paragraph (lazy), unless it opens something else.
        else if (!blank(lines[i]) && inner.length && !blank(inner[inner.length - 1]) && !startsBlock(lines[i])) inner.push(lines[i]);
        else break;
        i++;
      }
      out.push({ t: 'quote', blocks: parseBlocks(inner, depth + 1) });
      continue;
    }

    if (nest && LIST.test(line)) {
      const r = parseList(lines, i, depth);
      out.push(r.block);
      i = r.next;
      continue;
    }

    if (i + 1 < lines.length && line.includes('|') && isSepRow(lines[i + 1])) {
      const head = splitRow(line);
      const sep = splitRow(lines[i + 1]);
      if (head.length === sep.length && head.length > 0 && cellBudget >= head.length) {
        const align = sep.map(cellAlign);
        const rows: Inline[][][] = [];
        cellBudget -= head.length;
        let j = i + 2;
        // Out of budget: the rows left are read as ordinary text, none is lost.
        while (j < lines.length && !blank(lines[j]) && lines[j].includes('|') && cellBudget >= head.length) {
          cellBudget -= head.length;
          const cells = splitRow(lines[j]);
          // Rows are as wide as the header: extra cells are dropped, missing ones empty.
          rows.push(head.map((_, c) => parseInline(cells[c] ?? '')));
          j++;
        }
        out.push({ t: 'table', align, head: head.map((c) => parseInline(c)), rows });
        i = j;
        continue;
      }
    }

    // A paragraph runs until a blank line or the start of another block.
    // Trailing spaces stay until the inline pass: two of them make a hard line break.
    const para: string[] = [line.trimStart()];
    i++;
    while (i < lines.length && !blank(lines[i]) && !(depth < MAX_DEPTH ? startsBlock(lines[i]) : startsLeafBlock(lines[i]))) {
      para.push(lines[i].trimStart());
      i++;
    }
    para[para.length - 1] = para[para.length - 1].trimEnd();
    out.push({ t: 'p', inline: parseInline(para.join('\n')) });
  }
  return out;
}

function startsLeafBlock(line: string): boolean {
  return fenceOpen(line) !== null || headingOf(line) !== null || HR.test(line);
}

/** Whether a line cuts a paragraph short. An ordered list interrupts only when it starts at 1. */
function startsBlock(line: string): boolean {
  if (startsLeafBlock(line) || QUOTE.test(line)) return true;
  const m = LIST.exec(line);
  if (!m) return false;
  if (m[4] === undefined || m[4].trim() === '') return false; // an empty item does not interrupt
  return /^[-*+]$/.test(m[2]) || /^1[.)]$/.test(m[2]);
}

function stripIndent(line: string, n: number): string {
  let k = 0;
  while (k < n && line[k] === ' ') k++;
  return line.slice(k);
}

function parseList(lines: string[], from: number, depth: number): { block: Block; next: number } {
  const first = LIST.exec(lines[from])!;
  const ordered = /\d/.test(first[2]);
  const type = ordered ? first[2].slice(-1) : first[2];
  const start = ordered ? parseInt(first[2], 10) : 1;
  const baseIndent = first[1].length;
  const items: Block[][] = [];
  let i = from;

  while (i < lines.length) {
    const m = LIST.exec(lines[i]);
    if (!m || m[1].length > baseIndent + 1 || m[1].length < baseIndent) break;
    // A different bullet or number style starts another list.
    const same = ordered ? /\d/.test(m[2]) && m[2].slice(-1) === type : m[2] === type;
    if (!same) break;
    const markerWidth = m[1].length + m[2].length + (m[3] ? Math.min(m[3].length, 4) : 1);
    const body: string[] = [m[4] ?? ''];
    i++;
    while (i < lines.length) {
      const l = lines[i];
      if (blank(l)) {
        // A blank line belongs to the item only when more of the item follows it.
        let j = i;
        while (j < lines.length && blank(lines[j])) j++;
        if (j < lines.length && indentOf(lines[j]) >= markerWidth) {
          for (; i < j; i++) body.push('');
          continue;
        }
        break;
      }
      if (indentOf(l) >= markerWidth) {
        body.push(stripIndent(l, markerWidth));
        i++;
        continue;
      }
      // Lazy continuation of the item's last paragraph.
      if (!blank(body[body.length - 1]) && !startsBlock(l) && !LIST.test(l)) {
        body.push(l.trimStart());
        i++;
        continue;
      }
      break;
    }
    items.push(parseBlocks(body, depth + 1));
    // Blank lines between two items of the same list.
    let j = i;
    while (j < lines.length && blank(lines[j])) j++;
    if (j > i && j < lines.length) {
      const n = LIST.exec(lines[j]);
      if (n && n[1].length >= baseIndent && n[1].length <= baseIndent + 1 && (ordered ? /\d/.test(n[2]) && n[2].slice(-1) === type : n[2] === type)) i = j;
    }
  }
  return { block: { t: 'list', ordered, start, items }, next: i };
}

function indentOf(line: string): number {
  return line.length - line.trimStart().length;
}

function splitRow(line: string): string[] {
  let s = line.trim();
  if (s.startsWith('|')) s = s.slice(1);
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1);
  const cells: string[] = [];
  let cur = '';
  for (let k = 0; k < s.length; k++) {
    const c = s[k];
    if (c === '\\' && s[k + 1] === '|') {
      cur += '|';
      k++;
    } else if (c === '|') {
      cells.push(cur.trim());
      cur = '';
    } else cur += c;
  }
  cells.push(cur.trim());
  return cells;
}

function cellAlign(cell: string): Align {
  const l = cell.startsWith(':');
  const r = cell.endsWith(':');
  return l && r ? 'center' : r ? 'right' : l ? 'left' : null;
}

// ---- inline ----

const PUNCT = /[!-/:-@[-`{-~]/;
const isSpace = (c: string | undefined) => c === undefined || /\s/.test(c);
const isWord = (c: string | undefined) => c !== undefined && /[\p{L}\p{N}]/u.test(c);

/** Reads the inline markup of one block. Never throws. */
export function parseInline(src: string, depth = 0): Inline[] {
  // Searches that found no closer from here on: no later search for the same
  // marker can succeed, so it is not run again (keeps the reader linear).
  const noCloser = new Map<string, number>();
  return inline(src, depth, noCloser);
}

function inline(s: string, depth: number, noCloser: Map<string, number>): Inline[] {
  const out: Inline[] = [];
  let buf = '';
  const flush = () => {
    if (buf) out.push({ t: 'text', text: buf });
    buf = '';
  };
  const find = (marker: string, from: number, ok: (at: number) => boolean): number => {
    const dead = noCloser.get(marker);
    if (dead !== undefined && from >= dead) return -1;
    let at = s.indexOf(marker, from);
    while (at !== -1 && !ok(at)) at = s.indexOf(marker, at + 1);
    if (at === -1) noCloser.set(marker, Math.min(from, dead ?? from));
    return at;
  };

  let i = 0;
  while (i < s.length) {
    const c = s[i];

    if (c === '\\' && i + 1 < s.length) {
      if (s[i + 1] === '\n') {
        flush();
        out.push({ t: 'br' });
        i += 2;
      } else if (PUNCT.test(s[i + 1])) {
        buf += s[i + 1];
        i += 2;
      } else {
        buf += c;
        i++;
      }
      continue;
    }

    if (c === '\n') {
      // Two spaces before the line break is a hard break; otherwise it reads as a space.
      const hard = buf.endsWith('  ');
      buf = trimSpaces(buf);
      if (hard) {
        flush();
        out.push({ t: 'br' });
      } else buf += ' ';
      i++;
      continue;
    }

    if (c === '`') {
      let n = 1;
      while (s[i + n] === '`') n++;
      const run = '`'.repeat(n);
      // The closing run must be exactly as long as the opening one.
      let at = s.indexOf(run, i + n);
      while (at !== -1 && (s[at - 1] === '`' || s[at + n] === '`')) {
        let end = at;
        while (s[end] === '`') end++;
        at = s.indexOf(run, end);
      }
      if (at !== -1) {
        flush();
        let code = s.slice(i + n, at).replace(/\n/g, ' ');
        if (code.length > 2 && code.startsWith(' ') && code.endsWith(' ') && code.trim() !== '') code = code.slice(1, -1);
        out.push({ t: 'code', text: code });
        i = at + n;
      } else {
        buf += run;
        i += n;
      }
      continue;
    }

    if (depth < MAX_DEPTH && (c === '*' || c === '_' || c === '~')) {
      // "~~" strikes, "**" and "__" are bold, one "*" or "_" is italic. A lone "~" is text.
      const w = s[i + 1] === c ? 2 : c === '~' ? 0 : 1;
      if (w > 0) {
        const marker = c.repeat(w);
        const prev = s[i - 1];
        const next = s[i + w];
        // Opens before a non-space; "_" also never inside a word (snake_case).
        const canOpen = !isSpace(next) && !(c === '_' && isWord(prev)) && s[i + w] !== c;
        if (canOpen) {
          const closes = (at: number) => {
            if (at <= i + w || isSpace(s[at - 1])) return false;
            if (c === '_' && isWord(s[at + w])) return false;
            // Never half of a longer run: the "*" of "**a*" does not close on the first star.
            if (s[at + w] === c || s[at - 1] === c) return false;
            return true;
          };
          const at = find(marker, i + w, closes);
          if (at !== -1) {
            flush();
            const children = inline(s.slice(i + w, at), depth + 1, new Map());
            out.push({ t: c === '~' ? 'del' : w === 2 ? 'strong' : 'em', children });
            i = at + w;
            continue;
          }
        }
        buf += marker;
        i += w;
        continue;
      }
    }

    if ((c === '[' || (c === '!' && s[i + 1] === '[')) && depth < MAX_DEPTH) {
      const image = c === '!';
      const r = readLink(s, i + (image ? 1 : 0));
      if (r) {
        flush();
        const kids = inline(r.label, depth + 1, new Map());
        if (image) out.push(...(kids.length ? kids : []));
        else out.push({ t: 'link', href: safeHref(r.href), children: kids });
        i = r.end;
        continue;
      }
    }

    buf += c;
    i++;
  }
  flush();
  return out;
}

function trimSpaces(s: string): string {
  let e = s.length;
  while (e > 0 && s[e - 1] === ' ') e--;
  return s.slice(0, e);
}

/** `[label](url "title")` starting at the `[`. Returns where it ends, or null when it is not a link. */
function readLink(s: string, open: number): { label: string; href: string; end: number } | null {
  let depth = 0;
  let k = open;
  for (; k < s.length && k - open <= MAX_LABEL; k++) {
    const c = s[k];
    if (c === '\\') k++;
    else if (c === '[') depth++;
    else if (c === ']' && --depth === 0) break;
  }
  if (k >= s.length || k - open > MAX_LABEL || s[k + 1] !== '(') return null;
  const label = s.slice(open + 1, k);
  let p = 1;
  let j = k + 2;
  for (; j < s.length && j - k <= MAX_DEST; j++) {
    const c = s[j];
    if (c === '\\') j++;
    else if (c === '\n') return null;
    else if (c === '(') p++;
    else if (c === ')' && --p === 0) break;
  }
  if (j >= s.length || j - k > MAX_DEST) return null;
  // The url ends at the first space: whatever follows is the link's title.
  const dest = s.slice(k + 2, j).trim();
  const href = dest.startsWith('<') && dest.includes('>') ? dest.slice(1, dest.indexOf('>')) : dest.split(/\s/)[0];
  return { label, href, end: j + 1 };
}

/** Only addresses a person can read as a link are kept; `javascript:`, `data:` and the like are dropped. */
export function safeHref(href: string): string {
  const h = href.trim();
  return /^(https?:\/\/|mailto:)[^\s]+$/i.test(h) ? h : '';
}

/** The text of inline nodes with no markup: for the tests and for places that show plain text. */
export function inlineText(nodes: Inline[]): string {
  return nodes
    .map((n) => (n.t === 'text' || n.t === 'code' ? n.text : n.t === 'br' ? '\n' : inlineText(n.children)))
    .join('');
}
