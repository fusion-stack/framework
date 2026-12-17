package fusionstack

import "testing"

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
