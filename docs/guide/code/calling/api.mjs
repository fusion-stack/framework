// Calls a Fusion Stack API with fetch, in Node 18+, Deno, Bun or a browser.
const BASE_URL = process.env.API_URL ?? 'http://localhost:8000';
const KEY = process.env.API_KEY;

export class ApiError extends Error {
  constructor(status, errors) {
    super(errors[0]?.detail ?? `HTTP ${status}`);
    this.status = status;
    this.errors = errors;
    this.code = errors[0]?.code;
    this.requestId = errors[0]?.meta?.request_id;
  }
}

export async function api(path, { method = 'GET', body, idempotencyKey } = {}) {
  for (let attempt = 1; ; attempt++) {
    const response = await fetch(new URL(path, BASE_URL), {
      method,
      headers: {
        Authorization: `Bearer ${KEY}`,
        Accept: 'application/vnd.api+json',
        'Api-Version': '2026-11-30.atlas',
        ...(body && { 'Content-Type': 'application/vnd.api+json' }),
        ...(idempotencyKey && { 'Idempotency-Key': idempotencyKey }),
      },
      body: body && JSON.stringify(body),
    });

    // Rate limited: wait as long as the API says, then try again.
    if (response.status === 429 && attempt < 3) {
      await new Promise((resolve) => setTimeout(resolve, Number(response.headers.get('Retry-After')) * 1000));
      continue;
    }

    const document = response.status === 204 ? null : await response.json();

    if (!response.ok) {
      throw new ApiError(response.status, document.errors);
    }

    return document;
  }
}

// Every order, following the next links page by page.
export async function* allOrders(query = '') {
  let next = `/v1/orders?page[size]=100${query}`;

  while (next) {
    const page = await api(next);
    yield* page.data;
    next = page.links.next;
  }
}
