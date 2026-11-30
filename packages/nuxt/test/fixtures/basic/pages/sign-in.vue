<script setup lang="ts">
// Signs in during server rendering, so the response sets the token cookie.
useApiToken().value = 'fs_test_new';
</script>

<template>
  <p>Signed in</p>
</template>
