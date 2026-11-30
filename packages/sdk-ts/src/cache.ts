/**
 * Where the ETag cache keeps responses. `localStorage` and React Native's `AsyncStorage` both
 * fit as they are; `memoryStorage()` is the default.
 */
export interface CacheStorage {
  getItem(key: string): string | null | Promise<string | null>;
  setItem(key: string, value: string): void | Promise<void>;
  removeItem(key: string): void | Promise<void>;
}

export interface CachedResponse {
  etag: string;
  status: number;
  body: string;
}

export function memoryStorage(): CacheStorage {
  const items = new Map<string, string>();

  return {
    getItem: (key) => items.get(key) ?? null,
    setItem: (key, value) => void items.set(key, value),
    removeItem: (key) => void items.delete(key),
  };
}

/**
 * Keeps the last response with an ETag for each GET, so the next request for it sends
 * `If-None-Match` and a `304` reuses the stored body instead of downloading it again.
 */
export class EtagCache {
  constructor(
    private readonly storage: CacheStorage = memoryStorage(),
    private readonly prefix = 'fusion-stack:',
  ) {}

  async get(key: string): Promise<CachedResponse | null> {
    const raw = await this.storage.getItem(this.prefix + key);

    if (raw === null) {
      return null;
    }

    try {
      const entry = JSON.parse(raw) as Partial<CachedResponse>;

      return typeof entry.etag === 'string' && typeof entry.body === 'string' && typeof entry.status === 'number'
        ? { etag: entry.etag, status: entry.status, body: entry.body }
        : null;
    } catch {
      return null;
    }
  }

  async put(key: string, entry: CachedResponse): Promise<void> {
    await this.storage.setItem(this.prefix + key, JSON.stringify(entry));
  }

  async forget(key: string): Promise<void> {
    await this.storage.removeItem(this.prefix + key);
  }

  /**
   * The key for a request: the URL plus what the API varies on (`Api-Version`, `Authorization`,
   * `Accept`). The token is hashed so it is never written to storage.
   */
  static key(url: string, headers: Headers): string {
    return [url, headers.get('Api-Version') ?? '', hash(headers.get('Authorization') ?? ''), headers.get('Accept') ?? ''].join(' ');
  }
}

/** FNV-1a: enough to tell tokens apart in a cache key without storing them. */
function hash(value: string): string {
  let h = 0x811c9dc5;

  for (let i = 0; i < value.length; i++) {
    h ^= value.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }

  return (h >>> 0).toString(36);
}
