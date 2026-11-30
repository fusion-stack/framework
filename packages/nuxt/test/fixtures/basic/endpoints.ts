import { endpoint } from '@fusion-stack/client';

export interface Order {
  id: string;
  type: 'orders';
  reference: string;
  customer?: { id: string; type: 'customers'; name: string } | null;
}

export const listOrders = endpoint<{
  response: Order[];
  query: { include: 'customer'; fields: { orders: 'reference' | 'customer' }; filter: { status: 'eq' }; sort: 'reference'; page: 'cursor' };
  body: undefined;
}>('GET', '/v1/orders');

export const getOrder = endpoint<{ response: Order; params: { order: string | number }; body: undefined }>('GET', '/v1/orders/{order}');
