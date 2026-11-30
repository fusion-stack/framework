import { EtagCache, type CacheStorage } from './cache.js';
import { flatten, isJsonApiDocument } from './document.js';
import { ApiError, NetworkError } from './errors.js';
import { Query, type AnyQuery, type QuerySpec } from './query.js';

export type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

/** What a generated endpoint knows about itself. Every part is optional. */
export interface EndpointTypes {
  /** The flattened `data`, such as `Order` or `Order[]`. */
  response?: unknown;
  /** Path parameters, such as `{ order: string | number }` for `/v1/orders/{order}`. */
  params?: Record<string, string | number>;
  query?: QuerySpec;
  body?: unknown;
}

/** An endpoint, as the generator writes them: a method and a path template, with phantom types. */
export interface Endpoint<T extends EndpointTypes = EndpointTypes> {
  readonly method: Method;
  readonly path: string;
  /** Never set: carries T for type inference. */
  readonly types?: T;
}

export function endpoint<T extends EndpointTypes = EndpointTypes>(method: Method, path: string): Endpoint<T> {
  return { method, path };
}

type QueryOf<T extends EndpointTypes> = T['query'] extends QuerySpec ? T['query'] : AnyQuery;
type QueryInput<S extends QuerySpec> = Query<S> | ((query: Query<S>) => Query<S>);

export type CallOptions<T extends EndpointTypes> = RequestOptions<QueryOf<T>>
  & (T['params'] extends Record<string, string | number> ? { params: T['params'] } : { params?: never })
  & (T['body'] extends undefined ? { body?: never } : unknown extends T['body'] ? { body?: unknown } : { body: T['body'] });

export interface RequestOptions<S extends QuerySpec = AnyQuery> {
  query?: QueryInput<S>;
  body?: unknown;
  headers?: Record<string, string>;
  /** The key for a mutating request. Generated when omitted; false sends none and disables retries. */
  idempotencyKey?: string | false;
  /** Skip the ETag cache for this request. */
  cache?: false;
  signal?: AbortSignal;
}

export interface ApiResult<T> {
  /** The document's `data`, flattened with its relationships resolved; or the plain JSON body. */
  data: T;
  meta: Record<string, unknown>;
  links: Record<string, string | null>;
  status: number;
  headers: Headers;
  /** True when a `304` let the ETag cache serve the body. */
  cached: boolean;
}

export interface RetryOptions {
  /** Retries after the first attempt. Default 3. */
  retries?: number;
  /** The first backoff delay in ms, doubled each retry, with jitter. Default 300. */
  baseDelay?: number;
  /** Longest wait in ms. A `Retry-After` longer than this fails at once instead. Default 30000. */
  maxDelay?: number;
}

export interface ClientOptions {
  /** Where the API lives, such as `https://api.example.com`. Endpoint paths are added to it. */
  baseUrl: string;
  /** Sent as `Api-Version` on every request. Generated code passes the version it was made from. */
  version?: string;
  /** A bearer token, or a function returning one, called before each request. */
  token?: string | null | (() => string | null | undefined | Promise<string | null | undefined>);
  headers?: Record<string, string>;
  /** Retries on network errors, `429` and `5xx`. false turns them off. */
  retry?: RetryOptions | false;
  /** Keep responses with an ETag and revalidate them. A storage such as `localStorage`, or an EtagCache. */
  cache?: EtagCache | CacheStorage | false;
  fetch?: typeof fetch;
  /** For tests: how to wait between retries. */
  sleep?: (ms: number) => Promise<void>;
}

const MUTATING: readonly Method[] = ['POST', 'PUT', 'PATCH', 'DELETE'];

/**
 * Sends requests to a Fusion Stack API: JSON:API documents in and flattened objects out, typed
 * errors, idempotency keys, retries and an optional ETag cache.
 *
 *     const api = new Client({ baseUrl: 'https://api.example.com', version: '2026-11-30', token: () => auth.token });
 *     const { data } = await api.call(getOrder, { params: { order: 1 }, query: (q) => q.include('customer') });
 */
export class Client {
  private readonly cache: EtagCache | null;
  private readonly fetcher: typeof fetch;

  constructor(private readonly options: ClientOptions) {
    this.cache = options.cache === undefined || options.cache === false
      ? null
      : options.cache instanceof EtagCache ? options.cache : new EtagCache(options.cache);
    this.fetcher = options.fetch ?? ((input, init) => globalThis.fetch(input, init));
  }

  /** Call a generated endpoint. */
  async call<T extends EndpointTypes>(endpoint: Endpoint<T>, ...[options]: {} extends CallOptions<T> ? [CallOptions<T>?] : [CallOptions<T>]): Promise<ApiResult<T['response']>> {
    const params = (options?.params ?? {}) as Record<string, string | number>;
    const path = endpoint.path.replace(/\{(\w+)\}/g, (_, name: string) => {
      const value = params[name];

      if (value === undefined) {
        throw new TypeError(`Missing path parameter "${name}" for ${endpoint.method} ${endpoint.path}.`);
      }

      return encodeURIComponent(String(value));
    });

    return this.request(endpoint.method, path, options as RequestOptions<QueryOf<T>> | undefined) as Promise<ApiResult<T['response']>>;
  }

  get<T = unknown>(path: string, options?: RequestOptions): Promise<ApiResult<T>> {
    return this.request('GET', path, options);
  }

  post<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>> {
    return this.request('POST', path, { ...options, body });
  }

  patch<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>> {
    return this.request('PATCH', path, { ...options, body });
  }

  put<T = unknown>(path: string, body?: unknown, options?: RequestOptions): Promise<ApiResult<T>> {
    return this.request('PUT', path, { ...options, body });
  }

  delete<T = unknown>(path: string, options?: RequestOptions): Promise<ApiResult<T>> {
    return this.request('DELETE', path, options);
  }

  /** The next (or previous, first, last) page of a list, from its `links`. Null on the last page. */
  page<T>(result: ApiResult<T>, which: 'next' | 'prev' | 'first' | 'last' = 'next'): Promise<ApiResult<T> | null> {
    const link = result.links[which];

    return link ? this.request<T>('GET', link) : Promise.resolve(null);
  }

  async request<T = unknown, S extends QuerySpec = AnyQuery>(method: Method, path: string, options: RequestOptions<S> = {}): Promise<ApiResult<T>> {
    const url = this.url(path, options.query);
    const headers = await this.headers(method, options);
    const body = options.body === undefined ? undefined : JSON.stringify(options.body);
    const cacheKey = method === 'GET' && this.cache !== null && options.cache !== false ? EtagCache.key(url, headers) : null;
    const cached = cacheKey === null ? null : await this.cache!.get(cacheKey);

    if (cached !== null) {
      headers.set('If-None-Match', cached.etag);
    }

    const response = await this.send(url, { method, headers, ...(body === undefined ? {} : { body }), ...(options.signal ? { signal: options.signal } : {}) }, method === 'GET' || headers.has('Idempotency-Key'));

    if (response.status === 304 && cached !== null) {
      return result<T>(cached.body, cached.status, response.headers, true);
    }

    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }

    const text = await response.text();
    const etag = response.headers.get('ETag');

    if (cacheKey !== null && etag !== null) {
      await this.cache!.put(cacheKey, { etag, status: response.status, body: text });
    }

    return result<T>(text, response.status, response.headers, false);
  }

  /** Send, retrying network errors and 5xx when it is safe to repeat the request, and 429 always. */
  private async send(url: string, init: RequestInit, repeatable: boolean): Promise<Response> {
    const retry = this.options.retry === false ? { retries: 0 } : this.options.retry ?? {};
    const retries = retry.retries ?? 3;
    const maxDelay = retry.maxDelay ?? 30_000;
    const sleep = this.options.sleep ?? ((ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms)));

    for (let attempt = 0; ; attempt++) {
      let response: Response | null = null;
      let failure: unknown = null;

      try {
        response = await this.fetcher(url, init);
      } catch (error) {
        if (init.signal?.aborted) throw error;
        failure = error;
      }

      const retryable = response === null
        ? repeatable
        : response.status === 429 || (repeatable && (response.status >= 500 || await isInProgress(response)));

      if (!retryable || attempt >= retries) {
        if (response !== null) return response;
        throw new NetworkError(`Could not reach ${url}: ${failure instanceof Error ? failure.message : String(failure)}`, { cause: failure });
      }

      const backoff = Math.min(maxDelay, (retry.baseDelay ?? 300) * 2 ** attempt) * (0.5 + Math.random() / 2);
      const retryAfter = response === null ? null : retryAfterMs(response.headers.get('Retry-After'));

      if (retryAfter !== null && retryAfter > maxDelay) {
        return response!;
      }

      await sleep(retryAfter ?? backoff);
    }
  }

  private url(path: string, query: QueryInput<QuerySpec> | undefined): string {
    const url = /^https?:\/\//.test(path) ? path : this.options.baseUrl.replace(/\/+$/, '') + '/' + path.replace(/^\/+/, '');
    const built = typeof query === 'function' ? query(Query.create()) : query;
    const search = built?.toString() ?? '';

    return search === '' ? url : `${url}${url.includes('?') ? '&' : '?'}${search}`;
  }

  private async headers(method: Method, options: RequestOptions<QuerySpec>): Promise<Headers> {
    const headers = new Headers({ Accept: 'application/vnd.api+json', ...this.options.headers });

    if (this.options.version !== undefined) headers.set('Api-Version', this.options.version);
    if (options.body !== undefined) headers.set('Content-Type', 'application/vnd.api+json');

    const token = typeof this.options.token === 'function' ? await this.options.token() : this.options.token;
    if (token) headers.set('Authorization', `Bearer ${token}`);

    if (MUTATING.includes(method) && options.idempotencyKey !== false) {
      headers.set('Idempotency-Key', options.idempotencyKey ?? uuid());
    }

    for (const [name, value] of Object.entries(options.headers ?? {})) headers.set(name, value);

    return headers;
  }
}

function result<T>(text: string, status: number, headers: Headers, cached: boolean): ApiResult<T> {
  const body: unknown = text === '' ? null : JSON.parse(text);

  if (isJsonApiDocument(body)) {
    return { data: flatten(body) as T, meta: body.meta ?? {}, links: body.links ?? {}, status, headers, cached };
  }

  return { data: body as T, meta: {}, links: {}, status, headers, cached };
}

/** A 409 because the same Idempotency-Key is still running: retrying gets its response. */
async function isInProgress(response: Response): Promise<boolean> {
  if (response.status !== 409) return false;

  try {
    const body = (await response.clone().json()) as { errors?: { code?: string }[] };

    return body.errors?.[0]?.code === 'idempotency_in_progress';
  } catch {
    return false;
  }
}

function retryAfterMs(header: string | null): number | null {
  if (header === null) return null;
  if (/^\d+$/.test(header.trim())) return Number(header) * 1000;

  const at = Date.parse(header);

  return Number.isNaN(at) ? null : Math.max(0, at - Date.now());
}

function uuid(): string {
  const crypto = globalThis.crypto;

  if (typeof crypto?.randomUUID === 'function') return crypto.randomUUID();

  const bytes = new Uint8Array(16);
  if (typeof crypto?.getRandomValues === 'function') crypto.getRandomValues(bytes);
  else for (let i = 0; i < 16; i++) bytes[i] = Math.floor(Math.random() * 256);
  bytes[6] = (bytes[6]! & 0x0f) | 0x40;
  bytes[8] = (bytes[8]! & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');

  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}
