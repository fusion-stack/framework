import { createHmac } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { ApiError, Client, EtagCache, flatten, memoryStorage, NetworkError, query, signWebhook, verifyWebhook, type QuerySpec } from '../src/index.js';

type Call = { url: string; method: string; headers: Headers; body: string | undefined };

/** A fetch that answers from a list of responses in order, and records each request. */
function fakeFetch(...responses: (Response | Error | (() => Response))[]) {
  const calls: Call[] = [];
  const fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    calls.push({ url: String(input), method: init?.method ?? 'GET', headers: new Headers(init?.headers), body: init?.body as string | undefined });
    const next = responses.shift();
    if (next === undefined) throw new Error('No more fake responses.');
    if (next instanceof Error) throw next;
    return typeof next === 'function' ? next() : next;
  };
  return { fetch: fetch as typeof globalThis.fetch, calls };
}

const json = (body: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/vnd.api+json', ...headers } });

const error = (status: number, code: string, extra: Record<string, unknown> = {}, headers: Record<string, string> = {}) =>
  json({ errors: [{ status: String(status), code, title: 'Title', detail: `Detail for ${code}`, meta: { request_id: 'req_body' }, ...extra }] }, status, headers);

function client(fetch: typeof globalThis.fetch, extra: Partial<ConstructorParameters<typeof Client>[0]> = {}) {
  const sleeps: number[] = [];
  const api = new Client({ baseUrl: 'https://api.test/', version: '2026-11-30', fetch, sleep: async (ms) => void sleeps.push(ms), ...extra });
  return { api, sleeps };
}

describe('flatten', () => {
  it('resolves included relationships into nested objects, sharing each resource', () => {
    const data = flatten({
      data: [
        { type: 'orders', id: '1', attributes: { total: 300 }, relationships: { customer: { data: { type: 'customers', id: '7' } } } },
        { type: 'orders', id: '2', attributes: { total: 50 }, relationships: { customer: { data: { type: 'customers', id: '7' } }, lines: { data: [] }, coupon: { data: null } } },
        { type: 'orders', id: '3', attributes: {}, relationships: { customer: { data: { type: 'customers', id: '8' } }, referrer: { data: { type: 'customers', id: '1' } }, notes: { links: {} } } },
      ],
      included: [
        // Same id as an order, other type: must not be confused with order 1.
        { type: 'customers', id: '1', attributes: { name: 'Grace' } },
        { type: 'customers', id: '7', attributes: { name: 'Ada' }, relationships: { orders: { data: [{ type: 'orders', id: '1' }, { type: 'orders', id: '2' }] } } },
      ],
    }) as Record<string, any>[];

    expect(data[0]).toMatchObject({ id: '1', type: 'orders', total: 300, customer: { id: '7', type: 'customers', name: 'Ada' } });
    expect(data[0]!.customer).toBe(data[1]!.customer);
    // The customer's orders point back at the same order objects: a cycle, not copies.
    expect(data[0]!.customer.orders[0]).toBe(data[0]);
    expect(data[1]).toMatchObject({ lines: [], coupon: null });
    // Not included: identifier only. A relationship without data is left out.
    expect(data[2]!.customer).toEqual({ id: '8', type: 'customers' });
    expect(data[2]!.referrer).toEqual({ id: '1', type: 'customers', name: 'Grace' });
    expect(data[2]).not.toHaveProperty('notes');
  });

  it('handles a single resource and null data', () => {
    expect(flatten({ data: { type: 'orders', id: '1', attributes: { status: 'paid' } } })).toEqual({ id: '1', type: 'orders', status: 'paid' });
    expect(flatten({ data: null })).toBeNull();
  });
});

describe('query', () => {
  type Orders = QuerySpec & {
    include: 'customer' | 'customer.orders';
    fields: { orders: 'reference' | 'status'; customers: 'full_name' };
    filter: { status: 'eq' | 'in'; total_cents: 'gte' | 'lt' };
    sort: 'created_at' | 'total_cents';
    page: 'cursor';
  };

  it('builds parameters in a fixed order, whatever order they were set in', () => {
    const a = query<Orders>()
      .page({ size: 10, after: 'abc' })
      .sort('-total_cents', 'created_at')
      .filter('total_cents', 'gte', 100)
      .filter('status', 'in', ['paid', 'shipped'])
      .fields('orders', ['reference', 'status'])
      .fields('customers', ['full_name'])
      .include('customer', 'customer');
    const b = query<Orders>()
      .include('customer')
      .fields('customers', ['full_name'])
      .fields('orders', ['reference', 'status'])
      .filter('total_cents', 'gte', 100)
      .filter('status', 'in', ['paid', 'shipped'])
      .sort('-total_cents', 'created_at')
      .page({ after: 'abc', size: 10 });

    expect(a.toString()).toBe(
      'include=customer&fields[customers]=full_name&fields[orders]=reference,status&filter[total_cents][gte]=100&filter[status][in]=paid,shipped&sort=-total_cents,created_at&page[after]=abc&page[size]=10',
    );
    // Filters keep the order they were added in; everything else has a fixed order.
    expect(b.toString()).toBe(a.toString());
  });

  it('is immutable, replaces a repeated filter, and encodes values', () => {
    const base = query<Orders>().filter('status', 'paid');
    const changed = base.filter('status', 'shipped').filter('status', 'in', ['a&b', 'c d']);

    expect(base.toString()).toBe('filter[status]=paid');
    expect(changed.toString()).toBe('filter[status]=shipped&filter[status][in]=a%26b,c%20d');
  });

  it('rejects names the endpoint does not allow, at compile time', () => {
    const q = query<Orders>();
    // @ts-expect-error not an allowed include
    q.include('secrets');
    // @ts-expect-error not a field of orders
    q.fields('orders', ['total']);
    // @ts-expect-error status takes no range operator
    q.filter('status', 'gte', 1);
    // @ts-expect-error not a sort
    q.sort('-reference');
    // @ts-expect-error a cursor endpoint has no page number
    q.page({ number: 2 });
  });
});

describe('Client', () => {
  it('sends the version, token and JSON:API headers, and flattens the response', async () => {
    const { fetch, calls } = fakeFetch(json({ data: { type: 'orders', id: '1', attributes: { status: 'paid' } }, meta: { m: 1 }, links: { self: 'x' } }));
    const { api } = client(fetch, { token: async () => 'fs_test_1' });

    const result = await api.get('/v1/orders/1', { query: (q) => q.include('customer') });

    expect(calls[0]!.url).toBe('https://api.test/v1/orders/1?include=customer');
    expect(Object.fromEntries(calls[0]!.headers)).toMatchObject({ 'api-version': '2026-11-30', authorization: 'Bearer fs_test_1', accept: 'application/vnd.api+json' });
    expect(calls[0]!.headers.has('idempotency-key')).toBe(false);
    expect(result).toMatchObject({ data: { id: '1', type: 'orders', status: 'paid' }, meta: { m: 1 }, links: { self: 'x' }, status: 200, cached: false });
  });

  it('returns plain JSON bodies as they are, and null for an empty body', async () => {
    const { fetch } = fakeFetch(new Response('{"status":"queued"}', { status: 202 }), new Response(null, { status: 204 }));
    const { api } = client(fetch);

    expect((await api.post('/v1/orders/1/resend', { email: 'a@b.test' })).data).toEqual({ status: 'queued' });
    expect((await api.delete('/v1/orders/1')).data).toBeNull();
  });

  it('throws ApiError with the first error\'s code, pointer and request ID', async () => {
    const { fetch } = fakeFetch(
      json({ errors: [
        { status: '422', code: 'validation_failed', detail: 'This field is required.', source: { pointer: '/data/attributes/total_cents' } },
        { status: '422', code: 'validation_failed', detail: 'Too long.', source: { pointer: '/data/attributes/currency' } },
      ] }, 422, { 'X-Request-Id': 'req_header' }),
      new Response('<html>Bad gateway</html>', { status: 404 }),
    );
    const { api } = client(fetch);

    const e = await api.post('/v1/orders', {}).catch((e: unknown) => e);
    expect(e).toBeInstanceOf(ApiError);
    expect(e).toMatchObject({ status: 422, code: 'validation_failed', pointer: '/data/attributes/total_cents', requestId: 'req_header', message: 'This field is required.' });
    expect((e as ApiError).for('/data/attributes/currency')?.detail).toBe('Too long.');

    // No JSON body, no request ID header.
    await expect(api.get('/v1/x')).rejects.toMatchObject({ status: 404, code: 'http_error', pointer: null, requestId: null });
  });

  it('takes the request ID from the error body when the header is missing', async () => {
    const { fetch } = fakeFetch(error(404, 'not_found'));
    await expect(client(fetch).api.get('/v1/x')).rejects.toMatchObject({ requestId: 'req_body', code: 'not_found' });
  });

  it('adds one Idempotency-Key per mutating request and reuses it across retries', async () => {
    const { fetch, calls } = fakeFetch(error(503, 'server_error'), new Error('socket hang up'), json({ data: null }, 201), json({ data: null }, 201));
    const { api, sleeps } = client(fetch);

    await api.post('/v1/orders', { data: {} });
    await api.post('/v1/orders', { data: {} });

    const keys = calls.map((call) => call.headers.get('Idempotency-Key'));
    expect(keys[0]).toMatch(/^[0-9a-f-]{36}$/);
    expect(keys.slice(0, 3)).toEqual([keys[0], keys[0], keys[0]]);
    expect(keys[3]).not.toBe(keys[0]);
    expect(sleeps).toHaveLength(2);
    expect(calls[0]!.headers.get('Content-Type')).toBe('application/vnd.api+json');
  });

  it('does not repeat a mutating request without a key after a 5xx or network error', async () => {
    const { fetch, calls } = fakeFetch(error(500, 'server_error'), new Error('reset'));
    const { api } = client(fetch);

    await expect(api.post('/v1/orders', {}, { idempotencyKey: false })).rejects.toMatchObject({ status: 500 });
    await expect(api.post('/v1/orders', {}, { idempotencyKey: false })).rejects.toBeInstanceOf(NetworkError);
    expect(calls).toHaveLength(2);
    expect(calls[0]!.headers.has('Idempotency-Key')).toBe(false);
  });

  it('honours Retry-After on 429, backs off exponentially, and gives up after the retries', async () => {
    const { fetch, calls } = fakeFetch(
      error(429, 'rate_limited', {}, { 'Retry-After': '7' }),
      error(502, 'http_error'),
      error(502, 'http_error'),
      error(502, 'http_error'),
    );
    const { api, sleeps } = client(fetch, { retry: { retries: 3, baseDelay: 100 } });

    await expect(api.get('/v1/orders')).rejects.toMatchObject({ status: 502 });
    expect(calls).toHaveLength(4);
    expect(sleeps[0]).toBe(7000);
    // 100 * 2^1 and 100 * 2^2, each with jitter between half and all of it.
    expect(sleeps[1]).toBeGreaterThanOrEqual(100);
    expect(sleeps[1]).toBeLessThanOrEqual(200);
    expect(sleeps[2]).toBeGreaterThanOrEqual(200);
    expect(sleeps[2]).toBeLessThanOrEqual(400);
  });

  it('fails at once when Retry-After is longer than maxDelay, and never retries a 4xx', async () => {
    const { fetch, calls } = fakeFetch(error(429, 'rate_limited', {}, { 'Retry-After': '120' }), error(409, 'order_not_cancellable'));
    const { api, sleeps } = client(fetch, { retry: { maxDelay: 30_000 } });

    await expect(api.get('/v1/orders')).rejects.toMatchObject({ status: 429, code: 'rate_limited' });
    await expect(api.post('/v1/orders/1/cancel')).rejects.toMatchObject({ status: 409 });
    expect(calls).toHaveLength(2);
    expect(sleeps).toEqual([]);
  });

  it('retries a 409 idempotency_in_progress with the same key', async () => {
    const { fetch, calls } = fakeFetch(error(409, 'idempotency_in_progress'), json({ data: null }, 201));
    await client(fetch).api.post('/v1/orders', {});

    expect(calls).toHaveLength(2);
    expect(calls[1]!.headers.get('Idempotency-Key')).toBe(calls[0]!.headers.get('Idempotency-Key'));
  });

  it('revalidates with If-None-Match and serves a 304 from the cache, per version and token', async () => {
    const order = { data: { type: 'orders', id: '1', attributes: { status: 'paid' } } };
    const { fetch, calls } = fakeFetch(
      json(order, 200, { ETag: '"v1"' }),
      new Response(null, { status: 304, headers: { ETag: '"v1"' } }),
      json(order, 200, { ETag: '"other-token"' }),
    );
    const storage = memoryStorage();
    let token = 'a';
    const { api } = client(fetch, { cache: storage, token: () => token });

    await api.get('/v1/orders/1');
    const second = await api.get('/v1/orders/1');
    token = 'b';
    await api.get('/v1/orders/1');

    expect(calls[0]!.headers.has('If-None-Match')).toBe(false);
    expect(calls[1]!.headers.get('If-None-Match')).toBe('"v1"');
    expect(second).toMatchObject({ cached: true, status: 200, data: { id: '1', status: 'paid' } });
    // Another token is another cache entry.
    expect(calls[2]!.headers.has('If-None-Match')).toBe(false);
    // Tokens are never stored as they are.
    expect(EtagCache.key('u', new Headers({ Authorization: 'Bearer secret' }))).not.toContain('secret');
  });

  it('follows page links and calls generated endpoints with path parameters', async () => {
    const { fetch, calls } = fakeFetch(
      json({ data: [], links: { next: 'https://api.test/v1/orders?page%5Bafter%5D=x', prev: null } }),
      json({ data: [] , links: { next: null } }),
      json({ data: { type: 'orders', id: 'a/b', attributes: {} } }),
    );
    const { api } = client(fetch);

    const first = await api.get('/v1/orders');
    const second = await api.page(first);
    expect(calls[1]!.url).toBe('https://api.test/v1/orders?page%5Bafter%5D=x');
    expect(await api.page(second!)).toBeNull();
    expect(await api.page(first, 'prev')).toBeNull();

    await api.call({ method: 'GET', path: '/v1/orders/{order}' }, { params: { order: 'a/b' } } as never);
    expect(calls[2]!.url).toBe('https://api.test/v1/orders/a%2Fb');
    await expect(api.call({ method: 'GET', path: '/v1/orders/{order}' }, {} as never)).rejects.toThrow('Missing path parameter "order"');
  });
});

describe('webhooks', () => {
  const body = '{"id":"evt_1","type":"order.created"}';
  // What the PHP Signer produces: hex HMAC-SHA256 of "<t>.<body>".
  const php = (t: number, secret: string) => `t=${t},v1=${createHmac('sha256', secret).update(`${t}.${body}`).digest('hex')}`;

  it('verifies signatures made the way the API makes them', async () => {
    const header = php(1_000_000, 'whsec_a');

    expect(await signWebhook(body, 'whsec_a', 1_000_000)).toBe(header);
    expect(await verifyWebhook(body, header, 'whsec_a', { now: 1_000_100 })).toBe(true);
    expect(await verifyWebhook(`${body} `, header, 'whsec_a', { now: 1_000_100 })).toBe(false);
    expect(await verifyWebhook(body, header, 'whsec_b', { now: 1_000_100 })).toBe(false);
    expect(await verifyWebhook(body, header, 'whsec_a', { now: 1_000_301 })).toBe(false);
    expect(await verifyWebhook(body, header, 'whsec_a', { now: 999_699 })).toBe(false);
    expect(await verifyWebhook(body, header, 'whsec_a', { now: 1_000_500, tolerance: 600 })).toBe(true);
    // Any of several signatures, such as during a secret rotation.
    expect(await verifyWebhook(body, `${php(1_000_000, 'whsec_old')},${header.split(',')[1]}`, 'whsec_a', { now: 1_000_000 })).toBe(true);
    // A timestamp changed after signing, a missing timestamp, no header.
    expect(await verifyWebhook(body, header.replace('t=1000000', 't=1000001'), 'whsec_a', { now: 1_000_000 })).toBe(false);
    expect(await verifyWebhook(body, header.split(',')[1], 'whsec_a', { now: 1_000_000 })).toBe(false);
    expect(await verifyWebhook(body, null, 'whsec_a')).toBe(false);
    // The right signature with characters removed or added is not a match.
    expect(await verifyWebhook(body, header.slice(0, -2), 'whsec_a', { now: 1_000_000 })).toBe(false);
    expect(await verifyWebhook(body, `${header}00`, 'whsec_a', { now: 1_000_000 })).toBe(false);
  });
});
