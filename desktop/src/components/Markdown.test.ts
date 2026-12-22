import { describe, expect, it } from 'vitest';
import { render } from 'svelte/server';
import Markdown from './Markdown.svelte';
import { parseMarkdown } from '$lib/markdown';
import { MARKDOWN_ANSWER } from '$lib/desk/fixtures';

const html = (md: string) => render(Markdown, { props: { blocks: parseMarkdown(md).blocks } }).body;

describe('Markdown view', () => {
  it('draws the sample answer with real elements', () => {
    const out = html(MARKDOWN_ANSWER);
    for (const tag of ['<ul', '<ol', '<blockquote', '<pre', '<table', '<hr', '<strong', '<code']) expect(out).toContain(tag);
    expect(out).toContain('auth.go');
  });

  it('escapes HTML: nothing the answer holds becomes a tag', () => {
    const out = html('<script>alert(1)</script>\n\n**<img src=x onerror=alert(1)>** `<b>`\n\n```html\n<iframe src="//evil"></iframe>\n```');
    expect(out).not.toContain('<script');
    expect(out).not.toContain('<img');
    expect(out).not.toContain('<iframe');
    expect(out).not.toContain('<b>');
    expect(out).toContain('&lt;script');
  });

  it('a link is not an anchor, and an unsafe address is not shown', () => {
    const out = html('[ok](https://example.com/a) [male](javascript:alert(1)) ![alt](https://example.com/i.png)');
    expect(out).not.toContain('<a ');
    expect(out).not.toContain('<img');
    expect(out).not.toContain('href');
    expect(out).toContain('title="https://example.com/a"');
    expect(out).not.toContain('javascript');
    expect(out).toContain('alt');
  });

  it('a hostile code language is escaped in its attribute', () => {
    const out = html('```"onmouseover="alert(1)\nx\n```');
    expect(out).not.toMatch(/data-lang="[^"]*"onmouseover/);
  });
});
