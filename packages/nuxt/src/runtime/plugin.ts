import { Client, EtagCache, memoryStorage } from '@fusion-stack/client';
import { defineNuxtPlugin, useCookie, useRequestHeaders, useRuntimeConfig } from 'nuxt/app';

type PublicConfig = { baseUrl: string; version: string; tokenCookie: string | null; etagCache: boolean };

// One ETag cache for the browser session. Never on the server, where it would be shared by every visitor.
let browserCache: EtagCache | null = null;

/**
 * Provides `$api`: a Client per request on the server, so tokens never leak between visitors,
 * and one for the app in the browser.
 */
export default defineNuxtPlugin(() => {
  const config = useRuntimeConfig();
  const options = config.public['fusionStack'] as PublicConfig;
  const serverBaseUrl = import.meta.server ? (config['fusionStack'] as { serverBaseUrl?: string } | undefined)?.serverBaseUrl : undefined;
  const token = options.tokenCookie === null ? null : useCookie<string | null>(options.tokenCookie);
  // Pass the visitor's request ID on, so server logs tie the page to the API calls it made.
  const requestId = import.meta.server ? useRequestHeaders(['x-request-id'])['x-request-id'] : undefined;

  if (import.meta.client && options.etagCache && browserCache === null) {
    browserCache = new EtagCache(memoryStorage());
  }

  const api = new Client({
    baseUrl: serverBaseUrl || options.baseUrl || (import.meta.client ? window.location.origin : ''),
    ...(options.version === '' ? {} : { version: options.version }),
    token: () => token?.value ?? null,
    ...(requestId === undefined ? {} : { headers: { 'X-Request-Id': requestId } }),
    cache: import.meta.client && browserCache !== null ? browserCache : false,
  });

  return { provide: { api } };
});

declare module 'nuxt/app' {
  interface NuxtApp {
    $api: Client;
  }
}
