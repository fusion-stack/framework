<script setup lang="ts">
import { ApiError } from '@fusion-stack/client';
import { tokensStore } from '@app/client';

const email = ref('test@example.com');
const password = ref('password');
const error = ref('');
const api = useApi();
const token = useApiToken();

async function signIn() {
  error.value = '';
  try {
    const result = await api.call(tokensStore, {
      body: { data: { type: 'tokens', attributes: { email: email.value, password: password.value, name: 'Web' } } },
    });
    token.value = result.data.plain_text_token;
    await navigateTo('/');
  } catch (e) {
    // The API's error codes are stable, so branch on the code rather than the message.
    error.value = e instanceof ApiError && e.code === 'invalid_credentials' ? 'Wrong email address or password.' : String(e);
  }
}
</script>

<template>
  <div class="card">
    <h1>Sign in</h1>
    <form @submit.prevent="signIn">
      <label>Email <input v-model="email" type="email" autocomplete="username" required data-test="email"></label>
      <label>Password <input v-model="password" type="password" autocomplete="current-password" required data-test="password"></label>
      <p v-if="error" class="error" data-test="error">{{ error }}</p>
      <button class="primary" type="submit" data-test="sign-in">Sign in</button>
    </form>
  </div>
</template>
