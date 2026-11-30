<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

/**
 * Turns a JSON:API document's `data` into plain objects: `id`, `type`, the attributes, and each
 * relationship as the related resource from `included`. A resource already being expanded
 * higher up appears as `{type, id}`, so cycles end.
 */
final class Flattener
{
    /** @var array<string, array<array-key, mixed>> */
    private array $resources = [];

    /**
     * @param  array<array-key, mixed>  $document
     */
    public static function isJsonApi(array $document): bool
    {
        if (! array_key_exists('data', $document)) {
            return false;
        }

        $data = $document['data'];
        $first = is_array($data) && array_is_list($data) ? ($data[0] ?? null) : $data;

        return $data === null || $data === [] || (is_array($first) && is_string($first['type'] ?? null));
    }

    /**
     * @param  array<array-key, mixed>  $document
     */
    public static function flatten(array $document): mixed
    {
        $flattener = new self;
        $data = $document['data'] ?? null;
        $included = is_array($document['included'] ?? null) ? $document['included'] : [];
        $list = is_array($data) && array_is_list($data);

        foreach ([...($list ? $data : ($data === null ? [] : [$data])), ...$included] as $resource) {
            if (is_array($resource) && isset($resource['type'], $resource['id'])) {
                $flattener->resources[self::key($resource)] ??= $resource;
            }
        }

        if (! is_array($data)) {
            return null;
        }

        return $list
            ? array_map(fn (mixed $resource): mixed => is_array($resource) ? $flattener->resolve($resource, []) : $resource, $data)
            : $flattener->resolve($data, []);
    }

    /**
     * @param  array<array-key, mixed>  $identifier
     * @param  array<string, true>  $expanding
     * @return array<string, mixed>
     */
    private function resolve(array $identifier, array $expanding): array
    {
        $key = self::key($identifier);
        $flat = ['id' => $identifier['id'] ?? null, 'type' => $identifier['type'] ?? null];
        $resource = $this->resources[$key] ?? null;

        if ($resource === null || isset($expanding[$key])) {
            return $flat;
        }

        $expanding[$key] = true;

        foreach (is_array($resource['attributes'] ?? null) ? $resource['attributes'] : [] as $name => $value) {
            $flat[(string) $name] = $value;
        }

        foreach (is_array($resource['relationships'] ?? null) ? $resource['relationships'] : [] as $name => $relationship) {
            if (! is_array($relationship) || ! array_key_exists('data', $relationship)) {
                continue;
            }

            $related = $relationship['data'];
            $flat[(string) $name] = match (true) {
                ! is_array($related) => null,
                array_is_list($related) => array_map(fn (mixed $item): mixed => is_array($item) ? $this->resolve($item, $expanding) : $item, $related),
                default => $this->resolve($related, $expanding),
            };
        }

        return $flat;
    }

    /**
     * @param  array<array-key, mixed>  $resource
     */
    private static function key(array $resource): string
    {
        $type = $resource['type'] ?? '';
        $id = $resource['id'] ?? '';

        return (is_scalar($type) ? (string) $type : '')."\0".(is_scalar($id) ? (string) $id : '');
    }
}
