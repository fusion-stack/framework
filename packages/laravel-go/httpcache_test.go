package fusionstack

import (
	"testing"

	"github.com/fusion-stack/laravel-go/document"
)

func TestCacheControlIsWrittenAsSymfonyWritesIt(t *testing.T) {
	for value, want := range map[string]string{
		"private, max-age=10":  "max-age=10, private",
		"private, no-cache":    "no-cache, private",
		"max-age=60":           "max-age=60, private",
		"public, max-age=60":   "max-age=60, public",
		"s-maxage=60":          "s-maxage=60",
		"Max-Age=5, max-age=9": "max-age=5, private",
	} {
		if got := normalizeCacheControl(value); got != want {
			t.Errorf("normalizeCacheControl(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestIfNoneMatchComparesWeakly(t *testing.T) {
	for ifNoneMatch, want := range map[string]bool{
		`W/"abc"`:        true,
		`"abc"`:          true,
		`W/"x", W/"abc"`: true,
		"*":              true,
		`W/"abcd"`:       false,
		`W/"ab", W/"c"`:  false,
	} {
		if got := etagMatches(ifNoneMatch, `W/"abc"`); got != want {
			t.Errorf("etagMatches(%q) = %v", ifNoneMatch, got)
		}
	}
}

func TestResponseCacheKeysIgnoreParameterAndSetOrder(t *testing.T) {
	a := phpJSON(normaliseQuery(parseQuery("include=b,a&sort=-x,y&fields[o]=q,p"), ""))
	b := phpJSON(normaliseQuery(parseQuery("fields[o]=p,q&sort=-x,y&include=a,b"), ""))
	if a != b {
		t.Fatalf("%s != %s", a, b)
	}
	// Sorts are ordered, so their order still matters.
	if got := phpJSON(normaliseQuery(parseQuery("sort=y,-x"), "")); got != `{"sort":"y,-x"}` {
		t.Fatalf("got %s", got)
	}
}

func TestResponseCacheKeysHashThePartsAsPHPEncodesThem(t *testing.T) {
	// php -r 'echo json_encode(["path" => "/v1/x", "q" => [], "n" => null, "u" => "é\"", "a" => [1]]);'
	parts := document.NewObject("path", "/v1/x", "q", &document.Object{}, "n", nil, "u", "é\"", "a", []any{1})
	if got := phpJSON(parts); got != `{"path":"\/v1\/x","q":[],"n":null,"u":"\u00e9\"","a":[1]}` {
		t.Fatalf("got %s", got)
	}
}
