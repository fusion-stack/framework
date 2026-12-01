<script setup lang="ts">
import { ApiError } from '@fusion-stack/client';
import { invoiceEmailsStore, ordersIndex, type Order } from '@app/client';

const statuses = ['pending', 'paid', 'shipped', 'cancelled'] as const;
type Status = (typeof statuses)[number];

// The filter lives in the URL, as ?status=paid, so a filtered list can be shared and reloaded.
const route = useRoute();
const status = computed<Status | ''>({
  get: () => statuses.find((s) => s === route.query.status) ?? '',
  set: (value) => navigateTo({ query: value === '' ? {} : { status: value } }),
});

// Typed against the API: include('team') and filter('status', …) are checked when you build.
const { data, error, pending } = await useApiData(ordersIndex, () => ({
  query: (q) => {
    const query = q.include('team').fields('teams', ['name']);
    return status.value === '' ? query : query.filter('status', status.value);
  },
}));

const money = (order: Order) => new Intl.NumberFormat('en-GB', { style: 'currency', currency: order.currency }).format(order.total_cents / 100);

const api = useApi();
const to = ref('accounts@example.com');
const message = ref('');
const failed = ref(false);

async function sendInvoice(order: Order) {
  message.value = '';
  failed.value = false;
  try {
    // The client sends an Idempotency-Key, and reuses it if it retries, so a retry never sends two.
    await api.call(invoiceEmailsStore, {
      body: { data: { type: 'invoice-emails', attributes: { to: to.value }, relationships: { order: { data: { id: order.id } } } } },
    });
    message.value = `Sent the invoice for order ${order.id} to ${to.value}.`;
  } catch (e) {
    failed.value = true;
    // Your own error code from step 6, checked like any other.
    message.value = e instanceof ApiError && e.code === 'order_not_paid' ? `Order ${order.id} is not paid yet.` : String(e);
  }
}
</script>

<template>
  <h1>Orders</h1>

  <div class="bar">
    <label>Status
      <select v-model="status" data-test="status">
        <option value="">Any</option>
        <option v-for="s in statuses" :key="s" :value="s">{{ s }}</option>
      </select>
    </label>
    <label>Send invoices to <input v-model="to" type="email" data-test="to"></label>
  </div>

  <p v-if="message" :class="failed ? 'error' : 'notice'" data-test="message">{{ message }}</p>
  <p v-if="error" class="error">{{ error.message }} ({{ error.data?.code }})</p>

  <table :class="{ pending }">
    <thead><tr><th>Order</th><th>Team</th><th>Status</th><th>Total</th><th /></tr></thead>
    <tbody>
      <tr v-for="order in data?.data" :key="order.id" data-test="order">
        <td>{{ order.id }}</td>
        <td data-test="team">{{ order.team?.name }}</td>
        <td>{{ order.status }}</td>
        <td>{{ money(order) }}</td>
        <td><button @click="sendInvoice(order)">Send invoice</button></td>
      </tr>
    </tbody>
  </table>
</template>
