import { createServer, type IncomingHttpHeaders } from 'node:http';
import type { AddressInfo } from 'node:net';
import { fileURLToPath } from 'node:url';
import { $fetch, fetch, setup } from '@nuxt/test-utils/e2e';
import { beforeEach, describe, expect, it } from 'vitest';

// A stand-in for a Fusion Stack API that records what the Nuxt server sends it.
const requests: { url: string; headers: IncomingHttpHeaders }[] = [];
const api = createServer((req, res) => {
  requests.push({ url: req.url ?? '', headers: req.headers });
  res.setHeader('Content-Type', 'application/vnd.api+json');

  if (req.url?.startsWith('/v1/orders?')) {
    res.end(JSON.stringify({
      data: [
        { type: 'orders', id: '1', attributes: { reference: 'ORD-1' }, relationships: { customer: { data: { type: 'customers', id: '7' } } } },
        { type: 'orders', id: '2', attributes: { reference: 'ORD-2' }, relationships: { customer: { data: { type: 'customers', id: '7' } } } },
      ],
      included: [{ type: 'customers', id: '7', attributes: { name: 'Ada' } }],
      links: { next: 'http://api.test/v1/orders?page%5Bafter%5D=abc' },
      meta: { total: 42 },
    }));
    return;
  }

  res.statusCode = 404;
  res.setHeader('X-Request-Id', 'req_missing');
  res.end(JSON.stringify({ errors: [{ status: '404', code: 'not_found', title: 'Not Found', detail: 'The requested resource could not be found.' }] }));
});
await new Promise<void>((resolve) => api.listen(0, '127.0.0.1', resolve));

await setup({
  rootDir: fileURLToPath(new URL('./fixtures/basic', import.meta.url)),
  server: true,
  browser: false,
  nuxtConfig: { fusionStack: { serverBaseUrl: `http://127.0.0.1:${(api.address() as AddressInfo).port}` } },
});

beforeEach(() => void (requests.length = 0));

describe('server-side rendering', () => {
  it('renders flattened data, fetching a repeated query once', async () => {
    const html = await $fetch<string>('/');

    expect(html).toContain('ORD-1 for Ada');
    expect(html).toContain('ORD-2 for Ada');
    expect(html).toMatch(/<p id="same">true<\/p>/);
    expect(html).toContain('<p id="next">http://api.test/v1/orders?page%5Bafter%5D=abc</p>');
    expect(html).toContain('<p id="meta">42</p>');
    // The key is the query in canonical order, however it was built.
    expect(html).toContain('<p id="key">fusion-stack:2026-11-30 GET /v1/orders?include=customer&amp;filter[status]=paid&amp;sort=reference</p>');
    expect(requests.map((r) => r.url)).toEqual(['/v1/orders?include=customer&filter[status]=paid&sort=reference']);
  });

  it('sends the version and JSON:API Accept header, and no token without the cookie', async () => {
    await $fetch('/');

    expect(requests[0]!.headers).toMatchObject({ 'api-version': '2026-11-30', accept: 'application/vnd.api+json' });
    expect(requests[0]!.headers.authorization).toBeUndefined();
  });

  it('sends the token cookie as a bearer token, and passes the request ID on', async () => {
    await $fetch('/', { headers: { Cookie: 'other=1; fusion_stack_token=fs_test_abc', 'X-Request-Id': 'req_page' } });

    expect(requests[0]!.headers).toMatchObject({ authorization: 'Bearer fs_test_abc', 'x-request-id': 'req_page' });
  });

  it('sets the token cookie SameSite=Lax by default', async () => {
    const response = await fetch('/sign-in');

    expect(response.headers.get('set-cookie')?.split('; ').sort()).toEqual(['Path=/', 'SameSite=Lax', 'Secure', 'fusion_stack_token=fs_test_new']);
  });

  it('keeps each visitor\'s token to their own request', async () => {
    await Promise.all([
      $fetch('/', { headers: { Cookie: 'fusion_stack_token=one' } }),
      $fetch('/', { headers: { Cookie: 'fusion_stack_token=two' } }),
      $fetch('/'),
    ]);

    expect(requests.map((r) => r.headers.authorization ?? null).sort()).toEqual(['Bearer one', 'Bearer two', null]);
  });

  it('turns API errors into Nuxt errors that keep the code and request ID', async () => {
    const html = await $fetch<string>('/missing');

    expect(html).toContain('<p id="data">no data</p>');
    expect(html).toContain('<p id="error">404 not_found req_missing The requested resource could not be found.</p>');
    // The error is in the payload, so the browser hydrates the same state without refetching.
    expect(html).toContain('not_found');
    expect(requests).toHaveLength(1);
  });
});
