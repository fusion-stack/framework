package fusionstack

import (
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

func TestGeneratedRequestIDsAreReqAndALowercaseULID(t *testing.T) {
	before := time.Now().UnixMilli()
	id := newRequestID()
	if !regexp.MustCompile(`^req_[0-7][0-9a-hjkmnp-tv-z]{25}$`).MatchString(id) {
		t.Fatalf("%q is not req_ and a lowercase ULID", id)
	}
	// The first 10 digits are the timestamp in milliseconds.
	var millis int64
	for _, c := range id[4:14] {
		millis = millis*32 + int64(strings.IndexRune(crockford, c))
	}
	if millis < before || millis > time.Now().UnixMilli() {
		t.Fatalf("%q encodes %d, not the current time", id, millis)
	}
	if newRequestID() == id {
		t.Fatal("two IDs are the same")
	}
}

func TestOnlyIDsThatCannotForgeLogLinesAreKept(t *testing.T) {
	for id, valid := range map[string]bool{
		"client.abc-123:7_x":     true,
		strings.Repeat("a", 128): true,
		strings.Repeat("a", 129): false,
		"":                       false,
		"has spaces!":            false,
		"line\nbreak":            false,
	} {
		if validRequestID(id) != valid {
			t.Errorf("validRequestID(%q) = %v", id, !valid)
		}
	}
}

func TestValidationMessagesStopNamingTheField(t *testing.T) {
	for _, c := range [][3]string{
		{"The email field must be a valid email address.", "email", "This field must be a valid email address."},
		{"The selected status is invalid.", "data.attributes.status", "This field is invalid."},
		{"The full name field is required.", "full_name", "This field is required."},
		// "email" elsewhere in the message is not the field's name.
		{"Enter a valid email address.", "email", "Enter a valid email address."},
	} {
		if got := withoutFieldName(c[0], c[1]); got != c[2] {
			t.Errorf("withoutFieldName(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func testRegistry(t *testing.T) *registry {
	t.Helper()
	reg, err := newRegistry(&Versioning{
		Latest:     "2026-11-30.atlas",
		Default:    "2026-06-01",
		Versions:   map[string][]VersionChange{"2026-06-01": nil, "2026-11-30.atlas": nil},
		Retired:    []string{"2025-12-01"},
		Deprecated: map[string]Deprecation{"2026-06-01": {Sunset: "2027-06-01", Brownouts: []Brownout{{"2027-05-04 14:00", "2027-05-04 15:00"}}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	return reg
}

func at(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := moment(value, "test")
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}

func TestDeprecatedVersionsBrownOutThenRetireAtTheirSunset(t *testing.T) {
	reg := testRegistry(t)
	if _, err := reg.resolve("2026-06-01", at(t, "2027-05-04 13:59:59")); err != nil {
		t.Fatalf("before the brownout: %v", err)
	}
	_, err := reg.resolve("2026-06-01", at(t, "2027-05-04 14:30"))
	if err == nil || err.Code() != "api_version_brownout" || err.StatusCode() != 410 || err.Header().Get("Retry-After") != "1800" {
		t.Fatalf("during the brownout: %+v", err)
	}
	if _, err := reg.resolve("2026-06-01", at(t, "2027-05-04 15:00")); err != nil {
		t.Fatalf("after the brownout: %v", err)
	}
	if _, err := reg.resolve("2026-06-01", at(t, "2027-06-01")); err == nil || err.Code() != "api_version_retired" {
		t.Fatalf("at the sunset: %v", err)
	}
}

func TestInvalidVersioningStopsTheApplication(t *testing.T) {
	for _, versioning := range []Versioning{
		{Latest: "2026-06-01", Default: "2026-11-30"},
		{Latest: "2026-11-30.atlas", Versions: map[string][]VersionChange{"2026-11-30.zeus": nil}},
		{Latest: "2026-11-30", Retired: []string{"2026-11-30"}},
		{Latest: "2026-11-30", Deprecated: map[string]Deprecation{"2026-01-01": {}}},
		{Latest: "2026-02-30"},
	} {
		if _, err := newRegistry(&versioning); err == nil {
			t.Errorf("%+v was accepted", versioning)
		}
	}
}

func TestGlobsMatchLikeLaravelsStrIs(t *testing.T) {
	for _, c := range []struct {
		pattern, text string
		match         bool
	}{
		{"*", "anything", true},
		{"v1/*", "v1/orders/1", true},
		{"v1/*", "v2/orders", false},
		{"GET /v1/orders/*/summary", "GET /v1/orders/{order}/summary", true},
		{"GET /v1/orders", "GET /v1/orders/{order}", false},
		{"a*b*c", "abc", true},
		{"a*bc", "abc*", false},
	} {
		if glob(c.pattern, c.text) != c.match {
			t.Errorf("glob(%q, %q) = %v", c.pattern, c.text, !c.match)
		}
	}
}

var renameFullName = VersionChange{
	Description: "customer.name renamed to customer.full_name",
	Resources:   []string{"customers"},
	TransformRequest: func(doc *document.Object) {
		document.RenameAttribute(doc, []string{"customers"}, "name", "full_name")
	},
	TransformResponse: func(doc any) {
		document.RenameAttribute(doc, []string{"customers"}, "full_name", "name")
	},
}

func TestOlderRequestBodiesAreUpgradedBeforeTheHandlerReadsThem(t *testing.T) {
	r := &web.Request{Request: httptest.NewRequest(http.MethodPost, "/v1/customers",
		strings.NewReader(`{"data":{"type":"customers","attributes":{"name":"Ada","email":"ada@example.org"}}}`))}
	r.Header.Set("Content-Type", "application/vnd.api+json")
	state := &requestState{changes: []VersionChange{renameFullName}}
	if err := upgradeRequest(r, state, "POST /v1/customers"); err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	if string(body) != `{"data":{"type":"customers","attributes":{"full_name":"Ada","email":"ada@example.org"}}}` {
		t.Fatalf("the handler reads %s", body)
	}
	if r.ContentLength != int64(len(body)) {
		t.Errorf("Content-Length is %d for %d bytes", r.ContentLength, len(body))
	}
	if !slices.Equal(state.requestTypes, []string{"customers"}) {
		t.Errorf("request types are %v", state.requestTypes)
	}
}

func TestErrorsAboutARequestBodyNameItsFieldsAsTheClientSentThem(t *testing.T) {
	errorFor := func(requestTypes []string) string {
		res := web.Text(`{"errors":[{"status":"422","source":{"pointer":"/data/attributes/full_name"}}]}`).
			WithHeader("Content-Type", ContentType)
		transformResponse(res, []VersionChange{renameFullName}, "POST /v1/customers", requestTypes)

		return string(res.Body)
	}
	if got := errorFor([]string{"customers"}); !strings.Contains(got, `"/data/attributes/name"`) {
		t.Errorf("an error about a customers body points at %s", got)
	}
	// Without a customers body, the customers change does not apply to an error.
	if got := errorFor(nil); !strings.Contains(got, `"/data/attributes/full_name"`) {
		t.Errorf("an error about another body points at %s", got)
	}
}

func TestScopesMatchExactlyOrByWildcard(t *testing.T) {
	client := &ApiClient{Scopes: []string{"orders:*", "customers:read"}}
	for scope, want := range map[string]bool{
		"orders:write":    true,
		"customers:read":  true,
		"customers:write": false,
		// orders:* covers orders: scopes, not scopes that only start with orders.
		"ordersx:read": false,
	} {
		if client.HasScope(scope) != want {
			t.Errorf("HasScope(%q) = %v", scope, !want)
		}
	}
	if !(&ApiClient{Scopes: []string{"*"}}).HasScope("anything") {
		t.Error("* does not grant every scope")
	}
	if (&ApiClient{}).HasScope("orders:read") {
		t.Error("a client without scopes has one")
	}
}

func TestOnlyProductionTurnsTestKeysAwayUnlessTheyAreAllowed(t *testing.T) {
	for _, c := range []struct {
		key                 string
		production, allowed bool
		want                bool
	}{
		{"fs_test_abc", true, false, true},
		{"fs_test_abc", true, true, false},
		{"fs_test_abc", false, false, false},
		{"fs_live_abc", true, false, false},
		// The prefix is what counts, not fs_test_ somewhere in the key.
		{"fs_live_fs_test_", true, false, false},
	} {
		if got := keyTurnedAway(c.key, c.production, c.allowed); got != c.want {
			t.Errorf("keyTurnedAway(%q, %v, %v) = %v", c.key, c.production, c.allowed, got)
		}
	}
}

func TestUnknownRateLimitTiersFallBackToDefault(t *testing.T) {
	limits := New(func(cfg *Config) { cfg.RateLimit.Tiers["sandbox"] = Tier{Limit: 3, Per: time.Minute} }).config.RateLimit
	limit := func(client *ApiClient) int {
		tier, _ := limits.tierFor(client)

		return tier.Limit
	}
	for name, c := range map[string]struct {
		client *ApiClient
		want   int
	}{
		"a guest":                     {nil, 60},
		"a client without a tier":     {&ApiClient{ID: "a"}, 300},
		"a client in a tier":          {&ApiClient{ID: "b", RateLimitTier: "sandbox"}, 3},
		"a client in a mistyped tier": {&ApiClient{ID: "c", RateLimitTier: "sandbx"}, 300},
	} {
		if got := limit(c.client); got != c.want {
			t.Errorf("%s gets %d requests, want %d", name, got, c.want)
		}
	}
	delete(limits.Tiers, "guest")
	if got := limit(nil); got != 300 {
		t.Errorf("without a guest tier, a guest gets %d requests", got)
	}
}
