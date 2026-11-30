/** A JSON:API resource identifier: `{ type, id }`. */
export interface ResourceIdentifier {
  type: string;
  id: string;
}

export interface Relationship {
  data?: ResourceIdentifier | ResourceIdentifier[] | null;
  links?: Record<string, unknown>;
  meta?: Record<string, unknown>;
}

export interface ResourceObject extends ResourceIdentifier {
  attributes?: Record<string, unknown>;
  relationships?: Record<string, Relationship>;
  links?: Record<string, unknown>;
  meta?: Record<string, unknown>;
}

export interface JsonApiDocument {
  data?: ResourceObject | ResourceObject[] | null;
  included?: ResourceObject[];
  links?: Record<string, string | null>;
  meta?: Record<string, unknown>;
}

/**
 * A flattened resource: `id`, `type`, its attributes, and each relationship in the document as
 * the related resource. A related resource missing from `included` is left as `{ type, id }`.
 */
export type Resource = ResourceIdentifier & Record<string, unknown>;

export function isJsonApiDocument(body: unknown): body is JsonApiDocument {
  if (typeof body !== 'object' || body === null || !('data' in body)) {
    return false;
  }

  const data = (body as { data: unknown }).data;
  const first = Array.isArray(data) ? data[0] : data;

  return data === null || (Array.isArray(data) && data.length === 0) || isResourceObject(first);
}

/**
 * Turn a document's `data` into plain objects, resolving relationships from `included`. The same
 * resource is the same object wherever it appears, so a customer's orders that point back at the
 * customer form a cycle rather than copies.
 */
export function flatten(document: JsonApiDocument): Resource | Resource[] | null {
  const objects = new Map<string, ResourceObject>();

  for (const resource of [...asList(document.data), ...(document.included ?? [])]) {
    const key = keyOf(resource);

    if (!objects.has(key)) {
      objects.set(key, resource);
    }
  }

  const flattened = new Map<string, Resource>();

  const resolve = (identifier: ResourceIdentifier): Resource => {
    const key = keyOf(identifier);
    const existing = flattened.get(key);

    if (existing !== undefined) {
      return existing;
    }

    const object = objects.get(key);
    const resource: Resource = { id: identifier.id, type: identifier.type };
    flattened.set(key, resource);

    if (object === undefined) {
      return resource;
    }

    Object.assign(resource, object.attributes ?? {});

    for (const [name, relationship] of Object.entries(object.relationships ?? {})) {
      if (!('data' in relationship) || relationship.data === undefined) {
        continue;
      }

      resource[name] = relationship.data === null
        ? null
        : Array.isArray(relationship.data)
          ? relationship.data.map(resolve)
          : resolve(relationship.data);
    }

    return resource;
  };

  if (document.data === undefined || document.data === null) {
    return null;
  }

  return Array.isArray(document.data) ? document.data.map(resolve) : resolve(document.data);
}

function isResourceObject(value: unknown): value is ResourceObject {
  return typeof value === 'object' && value !== null && typeof (value as ResourceObject).type === 'string';
}

function asList(data: JsonApiDocument['data']): ResourceObject[] {
  return data === undefined || data === null ? [] : Array.isArray(data) ? data : [data];
}

function keyOf(identifier: ResourceIdentifier): string {
  return `${identifier.type}\u0000${identifier.id}`;
}
