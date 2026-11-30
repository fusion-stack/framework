/** One entry of a Fusion Stack error response's `errors` array. */
export interface ErrorObject {
  status?: string;
  code?: string;
  title?: string;
  detail?: string;
  source?: { pointer?: string; parameter?: string; header?: string };
  links?: Record<string, string>;
  meta?: Record<string, unknown>;
}

/**
 * An error response from the API. `code`, `pointer` and friends come from the first error;
 * `errors` has them all, such as every failed validation rule.
 */
export class ApiError extends Error {
  override readonly name = 'ApiError';

  /** The machine-readable code, such as `validation_failed`, or `http_error` without a body. */
  readonly code: string;
  readonly status: number;
  /** The JSON pointer of the field at fault, such as `/data/attributes/email`. */
  readonly pointer: string | null;
  /** The query parameter at fault, such as `include`. */
  readonly parameter: string | null;
  /** Quote it when reporting a problem: it finds the request in the server's logs. */
  readonly requestId: string | null;
  readonly errors: ErrorObject[];
  readonly headers: Headers;

  constructor(status: number, errors: ErrorObject[], headers: Headers) {
    const first = errors[0] ?? {};
    super(first.detail ?? first.title ?? `The API responded with ${status}.`);
    this.status = status;
    this.code = first.code ?? 'http_error';
    this.pointer = first.source?.pointer ?? null;
    this.parameter = first.source?.parameter ?? null;
    const metaId = first.meta?.['request_id'];
    this.requestId = headers.get('X-Request-Id') ?? (typeof metaId === 'string' ? metaId : null);
    this.errors = errors;
    this.headers = headers;
  }

  /** The error for a field, by its pointer, such as `/data/attributes/email`. */
  for(pointer: string): ErrorObject | undefined {
    return this.errors.find((error) => error.source?.pointer === pointer);
  }

  static async fromResponse(response: Response): Promise<ApiError> {
    let errors: ErrorObject[] = [];

    try {
      const body: unknown = await response.json();

      if (typeof body === 'object' && body !== null && Array.isArray((body as { errors?: unknown }).errors)) {
        errors = (body as { errors: ErrorObject[] }).errors;
      }
    } catch {
      // Not JSON, such as a proxy's HTML error page.
    }

    return new ApiError(response.status, errors, response.headers);
  }
}

/** The request never got a response, such as when the network is down or it timed out. */
export class NetworkError extends Error {
  override readonly name = 'NetworkError';

  constructor(message: string, options?: { cause?: unknown }) {
    super(message, options);
  }
}
