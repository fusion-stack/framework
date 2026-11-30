import { fileURLToPath } from 'node:url';
import { fetch, setup } from '@nuxt/test-utils/e2e';
import { describe, expect, it } from 'vitest';

await setup({
  rootDir: fileURLToPath(new URL('./fixtures/basic', import.meta.url)),
  server: true,
  browser: false,
  nuxtConfig: { fusionStack: { embeddable: true } },
});

describe('embeddable', () => {
  it('sets a token cookie that browsers keep in a cross-site iframe', async () => {
    const response = await fetch('/sign-in');

    expect(response.headers.get('set-cookie')?.split('; ').sort()).toEqual(['Partitioned', 'Path=/', 'SameSite=None', 'Secure', 'fusion_stack_token=fs_test_new']);
  });
});
