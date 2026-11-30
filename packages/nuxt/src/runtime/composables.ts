import { ApiError, query as newQuery, type ApiResult, type CallOptions, type Client, type Endpoint, type EndpointTypes, type Query, type QuerySpec } from '@fusion-stack/client';
import { createError, useAsyncData, useCookie, useNuxtApp, useRuntimeConfig, type AsyncData, type AsyncDataOptions, type CookieRef, type NuxtApp, type NuxtError } from 'nuxt/app';
import { toValue, type MaybeRefOrGetter } from 'vue';

/** The API client for this request: `const api = useApi(); await api.call(cancelOrder, { params: { order: 1 } })`. */
export function useApi(): Client {
  return useNuxtApp().$api;
}

/**
 * The bearer token cookie: set it after signing in, set it to null to sign out. It is sent on
 * every request, from the server and the browser.
 */
export function useApiToken(): CookieRef<string | null | undefined> {
  const { tokenCookie, embeddable } = useRuntimeConfig().public['fusionStack'] as { tokenCookie: string | null; embeddable: boolean };

  if (tokenCookie === null) {
    throw new Error('Token handling is off: set fusionStack.tokenCookie in nuxt.config to use useApiToken().');
  }

  return useCookie<string | null | undefined>(tokenCookie, embeddable
    // Browsers only keep cookies in a cross-site iframe when they are SameSite=None, which needs
    // Secure; Partitioned keeps them when third-party cookies are blocked.
    ? { sameSite: 'none', secure: true, partitioned: true }
    : { sameSite: 'lax', secure: !import.meta.dev });
}

/**
 * What `useApiData()` keeps in the payload: the flattened `data`, with `meta` and `links`.
 * Plain values only, so it survives server-side rendering.
 */
export interface ApiPayload<T> {
  data: T;
  meta: Record<string, unknown>;
  links: Record<string, string | null>;
}

/** The error data `useApiData()` errors carry, from the API's first error. */
export interface ApiErrorData {
  code: string;
  pointer: string | null;
  requestId: string | null;
  errors: ApiError['errors'];
}

type Options<T extends EndpointTypes> = MaybeRefOrGetter<CallOptions<T>>;

/**
 * Fetch a GET endpoint with `useAsyncData`: rendered on the server and reused on hydration.
 * The key is the endpoint, its parameters and its query in canonical order, so the same request
 * anywhere on the page is fetched once. Pass a getter or ref to refetch when it changes:
 *
 *     const page = ref(1);
 *     const { data } = await useApiData(listCustomers, () => ({ query: (q) => q.page({ number: page.value }) }));
 *     data.value?.data; // Customer[]
 */
export function useApiData<T extends EndpointTypes>(
  endpoint: Endpoint<T>,
  ...[options, asyncOptions]: {} extends CallOptions<T>
    ? [options?: Options<T>, asyncOptions?: AsyncDataOptions<ApiPayload<T['response']>>]
    : [options: Options<T>, asyncOptions?: AsyncDataOptions<ApiPayload<T['response']>>]
): AsyncData<ApiPayload<T['response']> | undefined, NuxtError<ApiErrorData> | undefined> {
  if (endpoint.method !== 'GET') {
    throw new TypeError(`useApiData() fetches GET endpoints; call ${endpoint.method} ${endpoint.path} with useApi().call().`);
  }

  const api = useApi();
  const { version } = useRuntimeConfig().public['fusionStack'] as { version: string };
  const current = (): CallOptions<T> => (toValue(options) ?? {}) as CallOptions<T>;

  return useAsyncData(() => apiDataKey(endpoint, current(), version), async () => {
    try {
      // call()'s rest parameter only makes options optional; they are always passed here.
      const call = api.call.bind(api) as (endpoint: Endpoint<T>, options: CallOptions<T>) => Promise<ApiResult<T['response']>>;
      const { data, meta, links } = await call(endpoint, current());

      return { data, meta, links };
    } catch (error) {
      throw error instanceof ApiError ? toNuxtError(error) : error;
    }
  }, { getCachedData: getCachedData<ApiPayload<T['response']>>, ...asyncOptions }) as AsyncData<ApiPayload<T['response']> | undefined, NuxtError<ApiErrorData> | undefined>;
}

/**
 * The `useAsyncData` key for a request: `fusion-stack:<version> GET /v1/orders/1?include=customer`.
 * Use it with `refreshNuxtData()` or `clearNuxtData()`.
 */
export function apiDataKey<T extends EndpointTypes>(endpoint: Endpoint<T>, options: CallOptions<T>, version = ''): string {
  const params = ((options as { params?: Record<string, string | number> }).params ?? {});
  const path = endpoint.path.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(String(params[name] ?? `{${name}}`)));
  const input = (options as { query?: Query<QuerySpec> | ((q: Query<QuerySpec>) => Query<QuerySpec>) }).query;
  const search = (typeof input === 'function' ? input(newQuery()) : input)?.toString() ?? '';

  return `fusion-stack:${version} ${endpoint.method} ${path}${search === '' ? '' : `?${search}`}`;
}

/**
 * Nuxt's default, plus: during server rendering, a request already made for this page is reused,
 * so components that need the same data share one fetch.
 */
function getCachedData<D>(key: string, nuxtApp: NuxtApp, context: { cause: string }): D | undefined {
  if (nuxtApp.isHydrating || (import.meta.server && context.cause === 'initial')) {
    return Object.hasOwn(nuxtApp.payload.data, key) ? (nuxtApp.payload.data[key] as D) : undefined;
  }

  return context.cause === 'initial' && Object.hasOwn(nuxtApp.static.data, key) ? (nuxtApp.static.data[key] as D) : undefined;
}

/** An ApiError as a NuxtError, which survives the trip from the server to the browser. */
function toNuxtError(error: ApiError): NuxtError<ApiErrorData> {
  return createError<ApiErrorData>({
    statusCode: error.status,
    statusMessage: error.errors[0]?.title ?? 'API error',
    message: error.message,
    data: { code: error.code, pointer: error.pointer, requestId: error.requestId, errors: error.errors },
  });
}
