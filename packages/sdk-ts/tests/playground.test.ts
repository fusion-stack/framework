import { describe, expect, it } from 'vitest';
import { ApiError, Client, memoryStorage } from '../src/index.js';
import * as api from './fixtures/api.js';

/**
 * Against the real Laravel playground. Runs when FUSION_STACK_API_URL is set, such as
 * `FUSION_STACK_API_URL=http://localhost:8000 npm test` in an orb with the playground running.
 * Reset the data first with `amp orb service restart playground`.
 */
const baseUrl = process.env['FUSION_STACK_API_URL'];

describe.skipIf(baseUrl === undefined)('the playground API', () => {
  const client = (token?: string, version: string = api.version) =>
    new Client({ baseUrl: baseUrl!, version, cache: memoryStorage(), ...(token === undefined ? {} : { token }) });

  it('lists orders with their customers, flattened, and pages through them', async () => {
    const first = await client().call(api.getV1Orders, { query: (q) => q.include('customer').sort('-total_cents').page({ size: 2 }) });

    expect(first.data).toHaveLength(2);
    expect(first.data[0]!.total_cents).toBeGreaterThanOrEqual(first.data[1]!.total_cents);
    expect(first.data[0]!.customer).toMatchObject({ type: 'customers', full_name: expect.any(String) });
    expect(first.headers.get('Api-Version')).toBe(api.version);

    const second = await client().page(first);
    expect(second!.data[0]!.id).not.toBe(first.data[0]!.id);
  });

  it('gets the older shape for an older version', async () => {
    const { data } = await client(undefined, '2026-06-01').call(api.getV1CustomersCustomer, { params: { customer: 1 } });

    expect(data).toHaveProperty('name');
    expect(data).not.toHaveProperty('full_name');
  });

  it('revalidates with the ETag', async () => {
    const api1 = client();
    await api1.call(api.getV1OrdersOrder, { params: { order: 3 } });
    const again = await api1.call(api.getV1OrdersOrder, { params: { order: 3 } });

    expect(again.cached).toBe(true);
    expect(again.data.id).toBe('3');
  });

  it('creates an order once per idempotency key and exposes typed errors', async () => {
    const body = { data: { type: 'orders' as const, attributes: { total_cents: 1999, currency: 'GBP' }, relationships: { customer: { data: { id: '1' } } } } };
    const key = `sdk-test-${Date.now()}`;
    const created = await client().call(api.postV1Orders, { body, idempotencyKey: key });
    const replayed = await client().call(api.postV1Orders, { body, idempotencyKey: key });

    expect(replayed.data.id).toBe(created.data.id);
    expect(replayed.headers.get('Idempotent-Replayed')).toBe('true');

    const invalid = await client().post('/v1/orders', { data: { type: 'orders', attributes: { currency: 'pounds' } } }).catch((e: unknown) => e);
    expect(invalid).toBeInstanceOf(ApiError);
    expect(invalid).toMatchObject({ status: 422, code: 'validation_failed', pointer: '/data/attributes/total_cents', requestId: expect.stringMatching(/^req_/) });

    await expect(client('fs_test_playground_read').call(api.postV1OrdersOrderCancel, { params: { order: 2 } })).rejects.toMatchObject({ status: 403, code: 'insufficient_scope' });
  });
});
