<script setup lang="ts">
// bin/release sets every package to the release version, so the client's is the docs' version.
import { version } from '../../../../packages/sdk-ts/package.json';
</script>

<template>
  <span class="VersionBadge">v{{ version }}</span>
</template>

<style scoped>
.VersionBadge {
  margin-left: 8px;
  padding: 0 8px;
  border: 1px solid var(--vp-c-brand-soft);
  border-radius: 999px;
  background-color: var(--vp-c-brand-soft);
  color: var(--vp-c-brand-1);
  font-family: var(--vp-font-family-mono);
  font-size: 12px;
  font-weight: 600;
  line-height: 22px;
  letter-spacing: 0;
}
</style>
