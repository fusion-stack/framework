package fusionstack

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/fusion-stack/laravel-go/document"
)

// Query strings are read and written the way PHP does, so every package agrees on which
// parameters a request has and builds the same links: fields[orders]=a,b and
// filter[total][gte]=1 nest, as PHP's parse_str nests them, and links are encoded as Laravel's
// Arr::query encodes them. Leaves are strings, or nil for an empty value, as Laravel's
// ConvertEmptyStringsToNull makes them.

// parseQuery returns the query string's parameters, nested on [...] and in the order they first
// appear.
func parseQuery(query string) *document.Object {
	parameters := &document.Object{}
	for pair := range strings.SplitSeq(query, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		key, value = urlDecode(key), urlDecode(value)
		name, rest := key, ""
		if i := strings.IndexByte(key, '['); i > 0 {
			name, rest = key[:i], key[i:]
		}
		// PHP turns dots and spaces in the top-level name into underscores.
		path := []string{strings.NewReplacer(".", "_", " ", "_").Replace(name)}
		for strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			if end < 0 {
				break
			}
			path = append(path, rest[1:end])
			rest = rest[end+1:]
		}
		var leaf any = value
		if value == "" {
			leaf = nil
		}
		insert(parameters, path, leaf)
	}

	return parameters
}

func insert(object *document.Object, path []string, value any) {
	key := path[0]
	if key == "" {
		// a[]=1: PHP appends with the next numeric key.
		next := 0
		for _, member := range object.Members {
			if n, err := strconv.Atoi(member.Name); err == nil && n >= next {
				next = n + 1
			}
		}
		key = strconv.Itoa(next)
	}
	if len(path) == 1 {
		object.Set(key, value)

		return
	}
	child, _ := object.Get(key)
	nested, ok := child.(*document.Object)
	if !ok {
		nested = &document.Object{}
		object.Set(key, nested)
	}
	insert(nested, path[1:], value)
}

// buildQuery builds a query string from nested parameters, as Laravel's Arr::query does: brackets
// for nesting and RFC 3986 percent-encoding. A nil value is written empty.
func buildQuery(parameters *document.Object) string {
	var pairs []string
	for _, member := range parameters.Members {
		pairs = flatten(urlEncode(member.Name), member.Value, pairs)
	}

	return strings.Join(pairs, "&")
}

func flatten(prefix string, value any, pairs []string) []string {
	switch value := value.(type) {
	case *document.Object:
		for _, member := range value.Members {
			pairs = flatten(prefix+"%5B"+urlEncode(member.Name)+"%5D", member.Value, pairs)
		}

		return pairs
	case nil:
		return append(pairs, prefix+"=")
	case string:
		return append(pairs, prefix+"="+urlEncode(value))
	}

	return append(pairs, prefix+"="+urlEncode(fmt.Sprint(value)))
}

// urlEncode percent-encodes everything but RFC 3986's unreserved characters.
func urlEncode(text string) string {
	var encoded strings.Builder
	for _, c := range []byte(text) {
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' {
			encoded.WriteByte(c)
		} else {
			fmt.Fprintf(&encoded, "%%%02X", c)
		}
	}

	return encoded.String()
}

// urlDecode decodes %XX escapes and + as a space, as PHP's urldecode does, keeping a malformed
// escape as it is.
func urlDecode(text string) string {
	decoded := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '+':
			decoded = append(decoded, ' ')
		case c == '%' && i+2 < len(text) && isHex(text[i+1]) && isHex(text[i+2]):
			n, _ := strconv.ParseUint(text[i+1:i+3], 16, 8)
			decoded = append(decoded, byte(n))
			i += 2
		default:
			decoded = append(decoded, c)
		}
	}

	return strings.ToValidUTF8(string(decoded), "\uFFFD")
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}
