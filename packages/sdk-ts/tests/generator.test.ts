import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { generate, type OpenApiDocument } from '../src/generator.js';
import { Client } from '../src/index.js';
import * as api from './fixtures/api.js';

// The playground's OpenAPI document, from `curl localhost:8000/openapi.json`.
const document = JSON.parse(readFileSync(new URL('./fixtures/openapi.json', import.meta.url), 'utf8')) as OpenApiDocument;

describe('generate', () => {
  it('matches the committed output, so changes to the generator show up as a diff', () => {
    // After a deliberate change, regenerate it: npm run fixtures --workspace packages/sdk-ts
    expect(generate(document, { runtime: '../../src/index.js' })).toBe(readFileSync(new URL('./fixtures/api.ts', import.meta.url), 'utf8'));
  });

  it('is deterministic whatever order the document lists things in', () => {
    const shuffled: OpenApiDocument = {
      ...document,
      paths: Object.fromEntries(Object.entries(document.paths ?? {}).reverse()),
      components: { schemas: Object.fromEntries(Object.entries(document.components?.schemas ?? {}).reverse()) },
    };

    expect(generate(shuffled)).toBe(generate(document));
  });

  it('pins the version and names endpoints after their operations', () => {
    const code = generate(document, { version: '2026-06-01' });

    expect(code).toContain("export const version = '2026-06-01';");
    expect(api.version).toBe('2026-11-30.atlas');
    expect(api.getV1OrdersOrder).toEqual({ method: 'GET', path: '/v1/orders/{order}' });
    expect(api.postV1OrdersOrderCancel).toEqual({ method: 'POST', path: '/v1/orders/{order}/cancel' });
  });

  it('types resources, relationships, enums, queries and bodies', () => {
    const code = generate(document);

    expect(code).toContain("status: 'pending' | 'paid' | 'shipped' | 'cancelled';");
    expect(code).toContain('customer?: Customer | null;');
    expect(code).toContain('orders?: Order[];');
    expect(code).toMatch(/filter: \{\n {6}status: 'eq' \| 'in';\n {6}total_cents: 'gte' \| 'lte' \| 'gt' \| 'lt';/);
    expect(code).toContain("sort: 'created_at' | 'total_cents' | 'reference';");
    expect(code).toContain("page: 'cursor';");
    expect(code).toContain("page: 'offset';");
  });

  it('handles odd names, nullable enums, empty successes and comment terminators', () => {
    const code = generate({
      openapi: '3.1.0',
      info: { title: 'Odd', version: "v'1" },
      paths: {
        '/things/{thing-id}': {
          delete: { operationId: '2 delete thing', summary: 'Ends */ a comment', responses: { '204': {} } },
          get: { responses: { '200': { content: { 'application/json': { schema: { type: 'object', properties: { 'a-b': { type: ['string', 'null'], enum: ['x', 'y'] } }, required: ['a-b'] } } } } } },
        },
      },
    });

    expect(code).toContain("export const version = 'v\\'1';");
    expect(code).toContain('export const _2DeleteThing = endpoint<{');
    expect(code).toContain('response: null;');
    expect(code).toContain("params: { 'thing-id': string | number };");
    expect(code).toContain("'a-b': 'x' | 'y' | null;");
    expect(code).toContain('/** Ends *\\/ a comment */');
    expect(code).toContain('export const getThingsThingId = endpoint<{');
  });
});

describe('generated endpoints', () => {
  it('type the client call: params, query, body and response', async () => {
    const client = new Client({ baseUrl: 'https://api.test', fetch: (async () => new Response('{"data":[]}')) as typeof fetch });

    const orders = await client.call(api.getV1Orders, { query: (q) => q.include('customer').filter('status', 'in', ['paid']).sort('-total_cents').page({ size: 5 }) });
    const first: api.Order | undefined = orders.data[0];
    void first?.customer?.full_name;

    // @ts-expect-error unknown include
    void client.call(api.getV1Orders, { query: (q) => q.include('secrets') });
    // @ts-expect-error cursor endpoint: no page numbers
    void client.call(api.getV1Orders, { query: (q) => q.page({ number: 2 }) });
    // @ts-expect-error total_cents has no `in`
    void client.call(api.getV1Orders, { query: (q) => q.filter('total_cents', 'in', [1]) });
    // @ts-expect-error path parameters are required
    void client.call(api.getV1OrdersOrder, {}).catch(() => undefined);
    // @ts-expect-error the body must match the request schema
    void client.call(api.postV1Orders, { body: { data: { type: 'customers' } } }).catch(() => undefined);
    // @ts-expect-error a GET takes no body
    void client.call(api.getV1Orders, { body: {} });
    // @ts-expect-error not a field of an order
    void (first?.full_name);

    expect(orders.data).toEqual([]);
  });
});
