/** Filter operators the API understands, as in `filter[total_cents][gte]=100`. */
export type Operator = 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in';

/**
 * What an endpoint accepts, which generated code fills in from the OpenAPI document:
 *
 *     type OrderQuery = {
 *       include: 'customer';
 *       fields: { orders: 'reference' | 'status' | 'customer'; customers: 'full_name' };
 *       filter: { status: 'eq' | 'in'; total_cents: 'gte' | 'lt' };
 *       sort: 'created_at' | 'total_cents';
 *       page: 'cursor';
 *     };
 */
export interface QuerySpec {
  include: string;
  fields: Record<string, string>;
  filter: Record<string, Operator>;
  sort: string;
  page: 'cursor' | 'offset';
}

/** Accepts anything, for endpoints without generated types. */
export type AnyQuery = QuerySpec;

export interface CursorPage {
  size?: number;
  after?: string;
  before?: string;
}

export interface OffsetPage {
  size?: number;
  number?: number;
}

type Scalar = string | number | boolean;
type FieldName<S extends QuerySpec, T extends keyof S['fields']> = S['fields'][T] & string;
type PageParams<S extends QuerySpec> = [S['page']] extends ['cursor'] ? CursorPage : [S['page']] extends ['offset'] ? OffsetPage : CursorPage & OffsetPage;

interface State {
  include: string[];
  fields: Record<string, string[]>;
  filters: [string, Operator | null, string][];
  sort: string[];
  page: Record<string, string>;
}

/**
 * Builds `include`, `fields`, `filter`, `sort` and `page` parameters, typed against the
 * endpoint's QuerySpec. Each call returns a new query, so a base query can be shared.
 */
export class Query<S extends QuerySpec = AnyQuery> {
  private constructor(private readonly state: State) {}

  static create<S extends QuerySpec = AnyQuery>(): Query<S> {
    return new Query<S>({ include: [], fields: {}, filters: [], sort: [], page: {} });
  }

  /** Relationships to include, such as `customer` or `customer.address`. */
  include(...paths: S['include'][]): Query<S> {
    return this.with({ include: unique([...this.state.include, ...paths]) });
  }

  /** Only these fields of a resource type. */
  fields<T extends keyof S['fields'] & string>(type: T, fields: FieldName<S, T>[]): Query<S> {
    return this.with({ fields: { ...this.state.fields, [type]: fields } });
  }

  /** `filter('status', 'paid')`, `filter('status', 'in', ['paid', 'shipped'])` or `filter('total_cents', 'gte', 100)`. */
  filter<F extends keyof S['filter'] & string>(name: F, value: Scalar): Query<S>;
  filter<F extends keyof S['filter'] & string>(name: F, operator: S['filter'][F], value: Scalar | Scalar[]): Query<S>;
  filter(name: string, ...args: [Scalar] | [Operator, Scalar | Scalar[]]): Query<S> {
    const [operator, value] = args.length === 1 ? [null, args[0]] : args;
    const filters = this.state.filters.filter(([n, o]) => n !== name || o !== operator);

    return this.with({ filters: [...filters, [name, operator, Array.isArray(value) ? value.map(String).join(',') : String(value)]] });
  }

  /** Sort fields in order of priority; prefix with `-` for descending. */
  sort(...fields: (S['sort'] | `-${S['sort']}`)[]): Query<S> {
    return this.with({ sort: fields });
  }

  page(page: PageParams<S>): Query<S> {
    const params: Record<string, string> = {};

    for (const [key, value] of Object.entries(page)) {
      if (value !== undefined) {
        params[key] = String(value);
      }
    }

    return this.with({ page: params });
  }

  /** The parameters in a fixed order, so equal queries give equal URLs. */
  params(): [string, string][] {
    const { include, fields, filters, sort, page } = this.state;
    const params: [string, string][] = [];

    if (include.length > 0) params.push(['include', include.join(',')]);
    for (const type of Object.keys(fields).sort()) params.push([`fields[${type}]`, (fields[type] ?? []).join(',')]);
    for (const [name, operator, value] of filters) params.push([operator === null ? `filter[${name}]` : `filter[${name}][${operator}]`, value]);
    if (sort.length > 0) params.push(['sort', sort.join(',')]);
    for (const key of Object.keys(page).sort()) params.push([`page[${key}]`, page[key] ?? '']);

    return params;
  }

  /** The query string without `?`, with brackets and commas left readable. */
  toString(): string {
    return this.params().map(([key, value]) => `${encode(key)}=${encode(value)}`).join('&');
  }

  private with(changes: Partial<State>): Query<S> {
    return new Query<S>({ ...this.state, ...changes });
  }
}

export function query<S extends QuerySpec = AnyQuery>(): Query<S> {
  return Query.create<S>();
}

function encode(value: string): string {
  return encodeURIComponent(value).replace(/%5B/gi, '[').replace(/%5D/gi, ']').replace(/%2C/gi, ',');
}

function unique<T>(values: T[]): T[] {
  return [...new Set(values)];
}
