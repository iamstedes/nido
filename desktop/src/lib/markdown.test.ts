import { describe, expect, it } from 'vitest';
import { inlineText, MAX_CELLS, MAX_INPUT, parseInline, parseMarkdown, safeHref, type Block, type Inline } from './markdown';
import { MARKDOWN_ANSWER } from './desk/fixtures';

const blocks = (s: string) => parseMarkdown(s).blocks;
const text = (b: Block | undefined) => (b && 'inline' in b ? inlineText(b.inline) : '');

/** Every string a tree holds, to check that markup never leaks into it as HTML. */
function walk(v: unknown, out: string[] = []): string[] {
  if (typeof v === 'string') out.push(v);
  else if (Array.isArray(v)) v.forEach((x) => walk(x, out));
  else if (v && typeof v === 'object') Object.values(v).forEach((x) => walk(x, out));
  return out;
}

describe('blocks', () => {
  it('reads headings, paragraphs and a rule', () => {
    const b = blocks('# Uno\n\nSecondo **blocco**\nsu due righe\n\n---\n\n###### Sei\n####### sette');
    expect(b.map((x) => x.t)).toEqual(['heading', 'p', 'hr', 'heading', 'p']);
    expect(b[0]).toMatchObject({ t: 'heading', level: 1 });
    expect(text(b[1])).toBe('Secondo blocco su due righe');
    expect(b[3]).toMatchObject({ level: 6 });
    // Seven # is not a heading.
    expect(text(b[4])).toBe('####### sette');
  });

  it('does not make a heading of "#tag" and drops a closing run of #', () => {
    const b = blocks('#tag\n\n## Titolo ##');
    expect(b[0].t).toBe('p');
    expect(text(b[1])).toBe('Titolo');
  });

  it('reads bullet and numbered lists, with the first number', () => {
    const b = blocks('- a\n- b\n\n3. tre\n4. quattro');
    expect(b[0]).toMatchObject({ t: 'list', ordered: false });
    expect((b[0] as Extract<Block, { t: 'list' }>).items).toHaveLength(2);
    expect(b[1]).toMatchObject({ t: 'list', ordered: true, start: 3 });
  });

  it('nests lists by indentation and keeps a paragraph after them', () => {
    const b = blocks('- a\n  - b\n    - c\n  - d\n- e\n\nfine');
    const top = b[0] as Extract<Block, { t: 'list' }>;
    expect(top.items).toHaveLength(2);
    const inner = top.items[0][1] as Extract<Block, { t: 'list' }>;
    expect(inner.t).toBe('list');
    expect(inner.items).toHaveLength(2);
    expect((inner.items[0][1] as Extract<Block, { t: 'list' }>).items).toHaveLength(1);
    expect(b[1].t).toBe('p');
  });

  it('keeps a list item that continues after a blank line', () => {
    const b = blocks('1. uno\n\n   ancora uno\n\n2. due');
    const l = b[0] as Extract<Block, { t: 'list' }>;
    expect(l.items).toHaveLength(2);
    expect(l.items[0]).toHaveLength(2);
  });

  it('a different bullet starts another list; a number in running text does not start one', () => {
    expect(blocks('- a\n* b').map((x) => x.t)).toEqual(['list', 'list']);
    expect(blocks('anno\n2026. fine').map((x) => x.t)).toEqual(['p']);
  });

  it('reads fenced code literally, with its language', () => {
    const b = blocks('```ts\nconst a = "**x**" // <b>\n  indented\n```\ndopo');
    expect(b[0]).toEqual({ t: 'code', lang: 'ts', text: 'const a = "**x**" // <b>\n  indented', closed: true });
    expect(text(b[1])).toBe('dopo');
  });

  it('an unclosed fence runs to the end and says so', () => {
    const b = blocks('prima\n\n```\nlinea 1\n\n# non un titolo');
    expect(b).toHaveLength(2);
    expect(b[1]).toMatchObject({ t: 'code', closed: false, text: 'linea 1\n\n# non un titolo' });
  });

  it('a longer fence is not closed by a shorter one, and ~~~ works', () => {
    const b = blocks('````\n```\ndentro\n```\n````\n\n~~~\nx\n~~~');
    expect(b[0]).toMatchObject({ t: 'code', text: '```\ndentro\n```', closed: true });
    expect(b[1]).toMatchObject({ t: 'code', text: 'x' });
  });

  it('reads quotes, also nested and with lists inside', () => {
    const b = blocks('> uno\n> > due\n> - voce');
    const q = b[0] as Extract<Block, { t: 'quote' }>;
    expect(q.t).toBe('quote');
    expect(q.blocks.map((x) => x.t)).toEqual(['p', 'quote', 'list']);
  });

  it('reads a simple table with alignment, padding short rows', () => {
    const b = blocks('| A | B | C |\n|:--|:-:|--:|\n| 1 | 2 |\n| x \\| y | 4 | 5 | extra |');
    const t = b[0] as Extract<Block, { t: 'table' }>;
    expect(t.t).toBe('table');
    expect(t.align).toEqual(['left', 'center', 'right']);
    expect(t.head.map(inlineText)).toEqual(['A', 'B', 'C']);
    expect(t.rows[0].map(inlineText)).toEqual(['1', '2', '']);
    expect(t.rows[1].map(inlineText)).toEqual(['x | y', '4', '5']);
  });

  it('a pipe line without a separator row stays a paragraph', () => {
    expect(blocks('a | b\nc | d').map((x) => x.t)).toEqual(['p']);
  });

  it('reads the whole fixture answer', () => {
    const b = blocks(MARKDOWN_ANSWER);
    expect(b.map((x) => x.t)).toEqual(['heading', 'p', 'list', 'list', 'quote', 'code', 'table', 'hr', 'p']);
  });

  it('handles empty input and only blank lines', () => {
    expect(blocks('')).toEqual([]);
    expect(blocks('\n  \n\t\n')).toEqual([]);
  });

  it('reads CRLF and tabs', () => {
    const b = blocks('- a\r\n\t- b\r\n');
    const l = b[0] as Extract<Block, { t: 'list' }>;
    expect(l.items[0][1].t).toBe('list');
  });
});

describe('inline', () => {
  const kinds = (s: string) => parseInline(s).map((n) => n.t);

  it('reads code, bold, italic and strike', () => {
    expect(parseInline('a `b *c*` **d** *e* _f_ __g__ ~~h~~')).toEqual([
      { t: 'text', text: 'a ' },
      { t: 'code', text: 'b *c*' },
      { t: 'text', text: ' ' },
      { t: 'strong', children: [{ t: 'text', text: 'd' }] },
      { t: 'text', text: ' ' },
      { t: 'em', children: [{ t: 'text', text: 'e' }] },
      { t: 'text', text: ' ' },
      { t: 'em', children: [{ t: 'text', text: 'f' }] },
      { t: 'text', text: ' ' },
      { t: 'strong', children: [{ t: 'text', text: 'g' }] },
      { t: 'text', text: ' ' },
      { t: 'del', children: [{ t: 'text', text: 'h' }] },
    ]);
  });

  it('nests emphasis', () => {
    const [n] = parseInline('**uno *due* tre**') as Extract<Inline, { t: 'strong' }>[];
    expect(n.t).toBe('strong');
    expect(n.children.map((c) => c.t)).toEqual(['text', 'em', 'text']);
  });

  it('leaves snake_case, lone markers and spaced stars as text', () => {
    expect(inlineText(parseInline('my_var_name 2 * 3 * 4 e ** non chiuso'))).toBe('my_var_name 2 * 3 * 4 e ** non chiuso');
    expect(kinds('my_var_name')).toEqual(['text']);
    expect(kinds('a * b * c')).toEqual(['text']);
    expect(kinds('un ~ da solo')).toEqual(['text']);
  });

  it('an unclosed backtick or bold stays literal', () => {
    expect(inlineText(parseInline('apri ` e **mai chiuso'))).toBe('apri ` e **mai chiuso');
  });

  it('a double-backtick span can hold a backtick', () => {
    expect(parseInline('``a ` b``')).toEqual([{ t: 'code', text: 'a ` b' }]);
  });

  it('backslash escapes a marker', () => {
    expect(inlineText(parseInline('\\*non\\* \\`x\\`'))).toBe('*non* `x`');
    expect(kinds('\\*non\\*')).toEqual(['text']);
  });

  it('a link is text with an address for the title, never an element to follow', () => {
    const [n] = parseInline('[la **nota**](https://example.com/a_(b) "titolo")') as Extract<Inline, { t: 'link' }>[];
    expect(n).toMatchObject({ t: 'link', href: 'https://example.com/a_(b)' });
    expect(inlineText([n])).toBe('la nota');
  });

  it('drops the address of an unsafe link but keeps its text', () => {
    for (const bad of ['javascript:alert(1)', 'JaVaScRiPt:alert(1)', 'data:text/html;base64,AAAA', 'file:///etc/passwd', '//example.com', ' vbscript:x']) {
      const [n] = parseInline(`[clic](${bad})`) as Extract<Inline, { t: 'link' }>[];
      expect(n.t).toBe('link');
      expect(n.href).toBe('');
      expect(inlineText([n])).toBe('clic');
    }
    expect(safeHref('mailto:a@example.com')).toBe('mailto:a@example.com');
    expect(safeHref('http://192.0.2.1/x')).toBe('http://192.0.2.1/x');
  });

  it('an image becomes its alt text', () => {
    expect(inlineText(parseInline('vedi ![grafico dei costi](https://example.com/a.png) sopra'))).toBe('vedi grafico dei costi sopra');
    expect(parseInline('![](x.png)')).toEqual([]);
  });

  it('an incomplete link stays literal', () => {
    expect(inlineText(parseInline('[testo](https://example.com'))).toBe('[testo](https://example.com');
    expect(inlineText(parseInline('[solo testo] (no)'))).toBe('[solo testo] (no)');
  });

  it('a hard break needs two spaces or a backslash; a plain newline reads as a space', () => {
    expect(kinds('a  \nb')).toEqual(['text', 'br', 'text']);
    expect(kinds('a\\\nb')).toEqual(['text', 'br', 'text']);
    expect(inlineText(parseInline('a\nb'))).toBe('a b');
  });
});

describe('safety: HTML stays text', () => {
  const hostile = [
    '<script>alert(1)</script>',
    '<img src=x onerror=alert(1)>',
    '<a href="javascript:alert(1)">x</a>',
    '<iframe src="//evil"></iframe>',
    '**<b>grassetto</b>** e `<u>x</u>`',
    '[<img src=x onerror=1>](javascript:alert(1))',
    '![<script>](x)',
    '&lt;script&gt; &#60;b&#62;',
  ];

  it('has no node type besides the known ones, and keeps the markup as characters', () => {
    const known = new Set(['text', 'code', 'strong', 'em', 'del', 'link', 'br', 'heading', 'p', 'list', 'quote', 'hr', 'table']);
    for (const h of hostile) {
      const { blocks: b } = parseMarkdown(h);
      const types: string[] = [];
      JSON.stringify(b, (k, v) => (k === 't' ? (types.push(v), v) : v));
      expect(types.every((t) => known.has(t) || t === 'code')).toBe(true);
    }
  });

  it('a script tag is literal text in a paragraph', () => {
    const [p] = blocks('<script>alert(1)</script>');
    expect(text(p)).toBe('<script>alert(1)</script>');
  });

  it('an onerror image is literal text', () => {
    expect(text(blocks('<img src=x onerror=alert(1)>')[0])).toBe('<img src=x onerror=alert(1)>');
  });

  it('html inside emphasis, code and code fences is literal', () => {
    expect(inlineText(parseInline('**<b>x</b>** `<u>y</u>`'))).toBe('<b>x</b> <u>y</u>');
    const [c] = blocks('```html\n<script>alert(1)</script>\n```');
    expect(c).toMatchObject({ t: 'code', lang: 'html', text: '<script>alert(1)</script>' });
  });

  it('entities are not decoded', () => {
    expect(text(blocks('&lt;script&gt; &#60;b&#62;')[0])).toBe('&lt;script&gt; &#60;b&#62;');
  });

  it('an unsafe link carries no address into the tree', () => {
    const strings = walk(blocks('[x](javascript:alert(1)) [y](https://example.com/ok)'));
    expect(strings.some((s) => s.startsWith('javascript'))).toBe(false);
    expect(strings).toContain('https://example.com/ok');
  });

  it('a hostile language tag is just a string', () => {
    const [c] = blocks('```"><script>alert(1)</script>\nx\n```');
    // Kept as a string: the view puts it in an attribute, which Svelte escapes.
    expect(c).toMatchObject({ t: 'code', lang: '"><script>alert(1)</script>', text: 'x' });
  });
});

describe('limits', () => {
  it('reads a very long line without slowing down', () => {
    const long = 'a'.repeat(MAX_INPUT - 10);
    const t0 = Date.now();
    const { blocks: b } = parseMarkdown(long);
    expect(Date.now() - t0).toBeLessThan(1000);
    expect(text(b[0]).length).toBe(long.length);
  });

  it('cuts input over the limit and says so', () => {
    const r = parseMarkdown('x'.repeat(MAX_INPUT + 500));
    expect(r.cut).toBe(true);
    expect(text(r.blocks[0]).length).toBe(MAX_INPUT);
    expect(parseMarkdown('x').cut).toBe(false);
  });

  it('does not take quadratic time on unclosed markers', () => {
    const cases = ['*a '.repeat(30000), '_a '.repeat(30000), '[a'.repeat(40000), '`a'.repeat(40000), '~~a '.repeat(20000), '![a](' + 'b'.repeat(90000), ' '.repeat(50000) + 'x'];
    for (const c of cases) {
      const t0 = Date.now();
      parseMarkdown(c);
      expect(Date.now() - t0).toBeLessThan(1500);
    }
  });

  it('does not take long on spaces in headings, fences and separators', () => {
    const sp = ' '.repeat(50000);
    for (const c of [`# a${sp}b`, '```' + sp + '`', `a | b\n|${sp}-${sp}|`, `- ${sp}x`, `> ${sp}x`]) {
      const t0 = Date.now();
      parseMarkdown(c);
      expect(Date.now() - t0).toBeLessThan(1000);
    }
  });

  it('stops nesting at a fixed depth instead of recursing forever', () => {
    const quotes = '> '.repeat(2000) + 'fondo';
    const lists = Array.from({ length: 2000 }, (_, i) => ' '.repeat(i * 2) + '- x').join('\n');
    const emph = '*a '.repeat(2000) + 'b' + '* '.repeat(2000);
    for (const c of [quotes, lists, emph]) expect(() => parseMarkdown(c)).not.toThrow();
    // Past the limit the text is still there.
    const flat = JSON.stringify(parseMarkdown(quotes).blocks);
    expect(flat).toContain('fondo');
  });

  it('survives every prefix of the sample answer (cut at any point)', () => {
    for (let i = 0; i <= MARKDOWN_ANSWER.length; i++) expect(() => parseMarkdown(MARKDOWN_ANSWER.slice(0, i))).not.toThrow();
  });
});

describe('review findings', () => {
  const cellsOf = (blocks: Block[]) => blocks.reduce((n, b) => (b.t === 'table' ? n + b.head.length + b.rows.reduce((m, r) => m + r.length, 0) : n), 0);

  it('bounds the cells a small input can generate, and keeps the rows left as text', () => {
    const n = 1000;
    const src = `|${Array(n).fill('a').join('|')}|\n|${Array(n).fill('---').join('|')}|\n${Array(n).fill('|').join('\n')}`;
    expect(src.length).toBeLessThan(10_000);
    const t0 = Date.now();
    const { blocks } = parseMarkdown(src);
    expect(Date.now() - t0).toBeLessThan(1000);
    expect(cellsOf(blocks)).toBeLessThanOrEqual(MAX_CELLS);
    // The rows that did not fit are still on screen, as plain paragraphs.
    expect(blocks.some((b) => b.t === 'p')).toBe(true);
  });

  it('keeps a normal table whole', () => {
    const { blocks } = parseMarkdown('| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |');
    const table = blocks.find((b) => b.t === 'table');
    expect(table && table.t === 'table' && table.rows.length).toBe(2);
    expect(blocks.some((b) => b.t === 'p')).toBe(false);
  });

  it('keeps a two-space hard line break in a paragraph, a list item and a lazy continuation', () => {
    const br = (inl: Inline[]) => inl.some((x) => x.t === 'br');
    const p = parseMarkdown('line one  \nline two').blocks[0];
    expect(p.t === 'p' && br(p.inline)).toBe(true);
    const soft = parseMarkdown('line one \nline two').blocks[0];
    expect(soft.t === 'p' && br(soft.inline)).toBe(false);
    // Trailing spaces on the last line are dropped.
    const last = parseMarkdown('line one  \nline two   ').blocks[0];
    expect(last.t === 'p' && last.inline.filter((x) => x.t === 'br').length).toBe(1);
    const list = parseMarkdown('- item one  \n  continues').blocks[0];
    expect(list.t).toBe('list');
    expect(JSON.stringify(list).includes('"t":"br"')).toBe(true);
    const lazy = parseMarkdown('- item one  \ncontinues lazily').blocks[0];
    expect(JSON.stringify(lazy).includes('"t":"br"')).toBe(true);
  });
});
