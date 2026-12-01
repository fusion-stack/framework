import { describe, expect, it } from 'vitest';
import { parseOptions } from '../src/options.js';

describe('parseOptions', () => {
  it('leaves everything not given undefined, so it is asked', () => {
    expect(parseOptions([])).toEqual({ directory: undefined, variant: undefined, mcp: undefined, webhooks: undefined, yes: false, help: false });
  });

  it('reads the directory, the variant and both parts, including --no- answers', () => {
    expect(parseOptions(['acme', '--nuxt', '--no-mcp', '--webhooks', '-y'])).toEqual({ directory: 'acme', variant: 'nuxt', mcp: false, webhooks: true, yes: true, help: false });
    expect(parseOptions(['--api']).variant).toBe('api');
  });

  it('rejects two variants or two directories', () => {
    expect(() => parseOptions(['--api', '--nuxt'])).toThrow('Choose one of --api and --nuxt.');
    expect(() => parseOptions(['one', 'two'])).toThrow('Give one directory');
  });
});
