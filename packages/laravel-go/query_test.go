package fusionstack

import (
	"strings"
	"testing"
	"time"

	"github.com/fusion-stack/laravel-go/document"
)

func encoded(t *testing.T, value any) string {
	t.Helper()
	body, err := document.Encode(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(body)
}

func TestQueryStringsNestBracketsAsPHPDoes(t *testing.T) {
	parsed := parseQuery("include=customer&fields%5Borders%5D=a,b&filter[total][gte]=10&page[size]=2&a.b=1&tags[]=x&tags[]=y")
	want := `{"include":"customer","fields":{"orders":"a,b"},"filter":{"total":{"gte":"10"}},"page":{"size":"2"},"a_b":"1","tags":{"0":"x","1":"y"}}`
	if got := encoded(t, parsed); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestLaterValuesWinAndPlusIsASpace(t *testing.T) {
	parsed := parseQuery("sort=a&sort=b+c&x=%E2%9C%93")
	if got := encoded(t, parsed); got != `{"sort":"b c","x":"✓"}` {
		t.Fatalf("got %s", got)
	}
}

func TestATruncatedEscapeIsKept(t *testing.T) {
	for _, text := range []string{"50%", "%4", "%zz"} {
		if got := urlDecode(text); got != text {
			t.Errorf("urlDecode(%q) = %q", text, got)
		}
	}
}

func TestLinksAreBuiltAsLaravelDoes(t *testing.T) {
	parameters := parseQuery("sort=-created_at&fields[orders]=a,b")
	parameters.Set("page", document.NewObject("size", 2, "after", "eyJ"))
	want := "sort=-created_at&fields%5Borders%5D=a%2Cb&page%5Bsize%5D=2&page%5Bafter%5D=eyJ"
	if got := buildQuery(parameters); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestEmptyValuesAreNullAndKeptEmptyInLinks(t *testing.T) {
	parameters := parseQuery("include=&fields[orders]=&sort=a")
	if got := encoded(t, parameters); got != `{"include":null,"fields":{"orders":null},"sort":"a"}` {
		t.Fatalf("got %s", got)
	}
	if got := buildQuery(parameters); got != "include=&fields%5Borders%5D=&sort=a" {
		t.Fatalf("got %s", got)
	}
}

func TestCursorsDecodeAsLaravelEncodesThem(t *testing.T) {
	// From the PHP playground: GET /v1/orders?page[size]=1, newest first.
	cursor, ok := decodeCursor("eyJvcmRlcnMuY3JlYXRlZF9hdCI6IjIwMjYtMTItMDEgMTg6NTI6MjMiLCJvcmRlcnMuaWQiOjE1LCJfcG9pbnRzVG9OZXh0SXRlbXMiOnRydWV9")
	if !ok {
		t.Fatal("the cursor did not decode")
	}
	if got := encoded(t, cursor); got != `{"orders.created_at":"2026-12-01 18:52:23","orders.id":15}` {
		t.Fatalf("got %s", got)
	}
	if _, ok := decodeCursor("zzz"); ok {
		t.Error("zzz decoded")
	}
	if _, ok := decodeCursor("WzFd"); ok {
		t.Error("a list is not a cursor")
	}
}

func TestCursorTimesBindAsTheTimeTheyCameFrom(t *testing.T) {
	// A zone other than UTC and sub-second digits, which a lossy format would drop.
	moment := time.Date(2026, 12, 17, 10, 15, 51, 309296000, time.FixedZone("CET", 3600))
	text := moment.UTC().Format(cursorTime)
	if text != "2026-12-17 09:15:51.309296" {
		t.Fatalf("cursors carry %q", text)
	}
	bound, ok := bindable(text).(time.Time)
	if !ok || !bound.Equal(moment) {
		t.Fatalf("bound %v", bindable(text))
	}
	if bindable("pending") != "pending" {
		t.Error("text that is not a time changed")
	}
}

func TestListsMapEachEntryAndKeepEmptyOnes(t *testing.T) {
	if got := mapList("a,,-b", strings.ToUpper); got != "A,,-B" {
		t.Fatalf("got %s", got)
	}
}
