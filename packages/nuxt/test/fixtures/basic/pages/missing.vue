<script setup lang="ts">
import { getOrder } from '../endpoints';

const { data, error } = await useApiData(getOrder, { params: { order: 999 } });
</script>

<template>
  <p id="data">{{ data === undefined ? 'no data' : 'data' }}</p>
  <p id="error">{{ error?.statusCode }} {{ error?.data?.code }} {{ error?.data?.requestId }} {{ error?.message }}</p>
</template>
