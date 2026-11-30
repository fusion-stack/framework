<script setup lang="ts">
import type { ApiError } from '@fusion-stack/client';
import { getV1Orders, postV1OrdersOrderCancel, type Order } from '../api';

const statuses = ['pending', 'paid', 'shipped', 'cancelled'] as const;
const status = ref<(typeof statuses)[number] | ''>('');
const sort = ref<'-created_at' | '-total_cents' | 'total_cents'>('-created_at');
const cursor = ref<string | null>(null);
watch([status, sort], () => (cursor.value = null));

// Rendered on the server, reused on hydration, and refetched when the refs change.
const { data, error, pending, refresh } = await useApiData(getV1Orders, () => ({
  query: (q) => {
    let query = q.include('customer').sort(sort.value).page({ size: 5, ...(cursor.value ? { after: cursor.value } : {}) });
    return status.value === '' ? query : query.filter('status', status.value);
  },
}));

const after = (link: string | null | undefined) => (link ? new URL(link, 'http://x').searchParams.get('page[after]') : null);

const token = useApiToken();
const api = useApi();
const message = ref('');

async function cancel(order: Order) {
  message.value = '';
  try {
    await api.call(postV1OrdersOrderCancel, { params: { order: order.id } });
    message.value = `Cancelled ${order.reference}.`;
    await refresh();
  } catch (e) {
    const err = e as ApiError;
    message.value = `${err.status} ${err.code}: ${err.message} (request ${err.requestId})`;
  }
}
</script>

<template>
  <main>
    <h1>Orders <small>@fusion-stack/nuxt playground</small></h1>

    <p class="bar">
      <label>Status
        <select v-model="status" data-test="status">
          <option value="">Any</option>
          <option v-for="s in statuses" :key="s" :value="s">{{ s }}</option>
        </select>
      </label>
      <label>Sort
        <select v-model="sort" data-test="sort">
          <option value="-created_at">Newest</option>
          <option value="-total_cents">Largest</option>
          <option value="total_cents">Smallest</option>
        </select>
      </label>
      <span v-if="token">Signed in with {{ token }} <button data-test="sign-out" @click="token = null">Sign out</button></span>
      <span v-else>Not signed in <button data-test="sign-in" @click="token = 'fs_test_playground_write'">Sign in (orders:write key)</button></span>
    </p>

    <p v-if="message" class="message" data-test="message">{{ message }}</p>
    <p v-if="error" class="message">{{ error.statusCode }} {{ error.data?.code }}: {{ error.message }}</p>

    <table :class="{ pending }">
      <thead><tr><th>Reference</th><th>Customer</th><th>Status</th><th>Total</th><th></th></tr></thead>
      <tbody>
        <tr v-for="order in data?.data" :key="order.id" data-test="order">
          <td>{{ order.reference }}</td>
          <td>{{ order.customer?.full_name }}</td>
          <td>{{ order.status }}</td>
          <td>{{ (order.total_cents / 100).toFixed(2) }} {{ order.currency }}</td>
          <td><button :data-test="`cancel-${order.id}`" @click="cancel(order)">Cancel</button></td>
        </tr>
      </tbody>
    </table>

    <p class="bar">
      <button :disabled="!cursor" @click="cursor = null">First page</button>
      <button :disabled="!data?.links.next" data-test="next" @click="cursor = after(data?.links.next)">Next page</button>
    </p>
  </main>
</template>

<style>
body { font: 14px system-ui, sans-serif; margin: 0; background: #f7f7f8; color: #1c1c1e; }
main { max-width: 860px; margin: 32px auto; padding: 0 16px; }
h1 small { font-size: 13px; font-weight: normal; color: #777; margin-left: 8px; }
.bar { display: flex; gap: 16px; align-items: center; flex-wrap: wrap; }
table { width: 100%; border-collapse: collapse; background: white; border: 1px solid #ddd; }
table.pending { opacity: 0.5; }
th, td { text-align: left; padding: 8px 10px; border-bottom: 1px solid #eee; }
.message { background: #fff4e5; border: 1px solid #f0c27b; padding: 8px 10px; border-radius: 6px; }
button { cursor: pointer; }
</style>
