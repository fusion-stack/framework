<script setup lang="ts">
const token = useApiToken();

function signOut() {
  token.value = null;
  return navigateTo('/login');
}
</script>

<template>
  <header>
    <NuxtLink to="/" class="brand">My App</NuxtLink>
    <button v-if="token" data-test="sign-out" @click="signOut">Sign out</button>
  </header>
  <main>
    <NuxtPage />
  </main>
</template>

<style>
body { font: 14px/1.5 system-ui, sans-serif; margin: 0; background: #f7f7f8; color: #1c1c1e; }
header { display: flex; justify-content: space-between; align-items: center; padding: 12px 24px; background: white; border-bottom: 1px solid #e3e3e6; }
.brand { font-weight: 600; color: inherit; text-decoration: none; }
main { max-width: 860px; margin: 32px auto; padding: 0 16px; }
h1 { font-size: 22px; margin: 0 0 16px; }
form, .bar { display: flex; gap: 12px; align-items: end; flex-wrap: wrap; }
label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: #555; }
input, select, button { font: inherit; padding: 6px 10px; border: 1px solid #ccc; border-radius: 6px; background: white; }
button { cursor: pointer; }
button.primary { background: #1c1c1e; color: white; border-color: #1c1c1e; }
button:disabled { opacity: 0.4; cursor: default; }
table { width: 100%; border-collapse: collapse; background: white; border: 1px solid #e3e3e6; margin: 16px 0; }
th, td { text-align: left; padding: 8px 12px; border-bottom: 1px solid #eee; }
.pending { opacity: 0.5; }
.notice { background: #eaf6ec; border: 1px solid #9fd3a8; padding: 8px 12px; border-radius: 6px; }
.error { background: #fdecec; border: 1px solid #f0a5a5; padding: 8px 12px; border-radius: 6px; }
.card { background: white; border: 1px solid #e3e3e6; border-radius: 8px; padding: 24px; max-width: 360px; margin: 64px auto; }
.card form { flex-direction: column; align-items: stretch; }
</style>
