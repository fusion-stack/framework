package fusionstack

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"time"

	"go.laravel.com/web"
)

// RequestIDHeader carries the request's ID, on the request and on the response.
const RequestIDHeader = "X-Request-Id"

type requestIDKey struct{}

// RequestID returns the Fusion Stack ID of the request ctx belongs to, or "" outside a request.
//
// Laravel assigns every request an ID of its own, which its log lines carry, and keeps a valid
// incoming one under the same rules. For a request that arrived without one, Laravel generates 32
// hex digits, while Fusion Stack sends req_ and a lowercase ULID, as the PHP package does.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)

	return id
}

// requestIDs assigns each request its ID before anything else runs, and sends it in the
// response's X-Request-Id header. It is global middleware, so it also runs for paths no route
// matches.
type requestIDs struct{}

func (requestIDs) Handle(r *web.Request, next web.Next) *web.Response {
	id := r.Header.Get(RequestIDHeader)
	if !validRequestID(id) {
		id = newRequestID()
	}

	res := next(r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	res.Header.Set(RequestIDHeader, id)

	return res
}

// validRequestID reports whether an incoming ID can be kept: 1 to 128 ASCII letters, digits, .,
// _, : or -. Anything else could forge log lines.
func validRequestID(id string) bool {
	if len(id) < 1 || len(id) > 128 {
		return false
	}
	for _, c := range []byte(id) {
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}

	return true
}

// crockford is the alphabet of ULIDs, Crockford's base 32, in lowercase.
const crockford = "0123456789abcdefghjkmnpqrstvwxyz"

// newRequestID returns req_ and a lowercase ULID.
func newRequestID() string {
	return "req_" + newULID()
}

// newULID returns a lowercase ULID: a 48-bit millisecond timestamp and 80 random bits, as 26
// base 32 digits.
func newULID() string {
	var ulid [16]byte
	binary.BigEndian.PutUint64(ulid[:8], uint64(time.Now().UnixMilli())<<16)
	rand.Read(ulid[6:])

	// 128 bits as 26 digits of 5 bits, the first digit holding the top 3.
	hi, lo := binary.BigEndian.Uint64(ulid[:8]), binary.BigEndian.Uint64(ulid[8:])
	var digits [26]byte
	for i := 25; i >= 0; i-- {
		digits[i] = crockford[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}

	return string(digits[:])
}
