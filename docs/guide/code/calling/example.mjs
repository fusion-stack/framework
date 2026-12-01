import { randomUUID } from 'node:crypto';
import { allOrders, api, ApiError } from './api.mjs';

for await (const order of allOrders('&filter[status]=paid')) {
  console.log(order.id, order.attributes.reference, order.attributes.total_cents);
}

// The same key on every retry of this order, so it is created once.
const idempotencyKey = randomUUID();
const { data: order } = await api('/v1/orders', {
  method: 'POST',
  idempotencyKey,
  body: {
    data: {
      type: 'orders',
      attributes: { total_cents: 4999, currency: 'GBP' },
      relationships: { customer: { data: { type: 'customers', id: '1' } } },
    },
  },
});
console.log('created', order.id);

try {
  await api('/v1/orders/999999');
} catch (error) {
  if (!(error instanceof ApiError)) throw error;
  console.log(error.status, error.code, error.requestId);
}
