<script setup lang="ts">
import { listOrders } from '../endpoints';

// The same request twice, with the query built in another order: one fetch, one payload entry.
const { data } = await useApiData(listOrders, { query: (q) => q.include('customer').filter('status', 'paid').sort('reference') });
const { data: again } = await useApiData(listOrders, { query: (q) => q.sort('reference').filter('status', 'paid').include('customer') });
const key = apiDataKey(listOrders, { query: (q) => q.sort('reference').filter('status', 'paid').include('customer') }, '2026-11-30');
</script>

<template>
  <ul>
    <li v-for="order in data?.data" :key="order.id" class="order">{{ order.reference }} for {{ order.customer?.name }}</li>
  </ul>
  <p id="same">{{ data === again || JSON.stringify(data) === JSON.stringify(again) }}</p>
  <p id="next">{{ data?.links.next }}</p>
  <p id="meta">{{ data?.meta.total }}</p>
  <p id="key">{{ key }}</p>
</template>
