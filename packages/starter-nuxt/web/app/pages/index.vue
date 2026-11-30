<script setup lang="ts">
import { ApiError } from '@fusion-stack/client';
import { teamsDestroy, teamsIndex, teamsStore, type Team } from '@app/client';

const plans = ['free', 'pro', 'enterprise'] as const;
type Plan = (typeof plans)[number];

const plan = ref<Plan | ''>('');
const sort = ref<'-created_at' | 'name'>('-created_at');
const cursor = ref<string | null>(null);
watch([plan, sort], () => (cursor.value = null));

// Rendered on the server, reused when the page hydrates, and refetched when the refs change.
const { data, error, pending, refresh } = await useApiData(teamsIndex, () => ({
  query: (q) => {
    const query = q.sort(sort.value).page({ size: 10, ...(cursor.value ? { after: cursor.value } : {}) });
    return plan.value === '' ? query : query.filter('plan', plan.value);
  },
}));

// An expired or revoked token: sign in again.
const token = useApiToken();
watchEffect(() => {
  if (error.value?.statusCode === 401) {
    token.value = null;
    navigateTo('/login');
  }
});

const after = (link: string | null | undefined) => (link ? new URL(link, 'http://x').searchParams.get('page[after]') : null);

const api = useApi();
const name = ref('');
const newPlan = ref<Plan>('free');
const message = ref('');
const failed = ref(false);

async function create() {
  message.value = '';
  failed.value = false;
  try {
    const result = await api.call(teamsStore, { body: { data: { type: 'teams', attributes: { name: name.value, plan: newPlan.value } } } });
    message.value = `Created ${result.data.name}.`;
    name.value = '';
    // Back to the first page, where the newest team is. Changing the cursor refetches.
    if (cursor.value === null) {
      await refresh();
    } else {
      cursor.value = null;
    }
  } catch (e) {
    message.value = describe(e);
  }
}

async function remove(team: Team) {
  message.value = '';
  failed.value = false;
  try {
    await api.call(teamsDestroy, { params: { team: team.id } });
    message.value = `Deleted ${team.name}.`;
    await refresh();
  } catch (e) {
    message.value = describe(e);
  }
}

// Every API error has a stable code, and a request ID to find it in the API's logs.
function describe(e: unknown): string {
  failed.value = true;

  return e instanceof ApiError ? `${e.message} (${e.code}, request ${e.requestId})` : String(e);
}
</script>

<template>
  <h1>Teams</h1>

  <form data-test="create" @submit.prevent="create">
    <label>Name <input v-model="name" required maxlength="255" data-test="name"></label>
    <label>Plan
      <select v-model="newPlan" data-test="new-plan">
        <option v-for="p in plans" :key="p" :value="p">{{ p }}</option>
      </select>
    </label>
    <button class="primary" type="submit" data-test="add">Add team</button>
  </form>

  <p v-if="message" :class="failed ? 'error' : 'notice'" data-test="message">{{ message }}</p>
  <p v-if="error && error.statusCode !== 401" class="error">{{ error.message }} ({{ error.data?.code }})</p>

  <div class="bar" style="margin-top: 24px">
    <label>Plan
      <select v-model="plan" data-test="plan">
        <option value="">Any</option>
        <option v-for="p in plans" :key="p" :value="p">{{ p }}</option>
      </select>
    </label>
    <label>Sort
      <select v-model="sort" data-test="sort">
        <option value="-created_at">Newest</option>
        <option value="name">Name</option>
      </select>
    </label>
  </div>

  <table :class="{ pending }">
    <thead><tr><th>Name</th><th>Plan</th><th>Created</th><th /></tr></thead>
    <tbody>
      <tr v-for="team in data?.data" :key="team.id" data-test="team">
        <td>{{ team.name }}</td>
        <td>{{ team.plan }}</td>
        <td>{{ team.created_at ? new Date(team.created_at).toLocaleDateString('en-GB') : '' }}</td>
        <td><button :data-test="`delete-${team.id}`" @click="remove(team)">Delete</button></td>
      </tr>
    </tbody>
  </table>

  <div class="bar">
    <button :disabled="!cursor" @click="cursor = null">First page</button>
    <button :disabled="!data?.links.next" data-test="next" @click="cursor = after(data?.links.next)">Next page</button>
  </div>
</template>
