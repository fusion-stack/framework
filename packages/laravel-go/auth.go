package fusionstack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// API clients and scopes, as the PHP package's ResolveClient and AuthorizeScopes middleware and
// ApiKey model provide them.
//
// Each request to an API route is resolved to an ApiClient, or to a guest. Authorization: Bearer
// fs_live_… and fs_test_… keys from the api_keys table are resolved by the package itself;
// Config.ClientResolver adds your own authentication, which runs first. A client's pinned version
// is used when a request has no Api-Version header. Routes ask for scopes with RequiresScope.

// ApiClient is who made a request.
type ApiClient struct {
	// ID is stable and unique across ways of authenticating, such as api_key:42.
	ID string
	// Scopes are the granted scopes. * grants every scope, and orders:* every orders: scope.
	Scopes []string
	// Version is the pinned API version, used when a request has no Api-Version header.
	Version string
	// RateLimitTier is the rate limit tier, or empty for the default tier.
	RateLimitTier string
	// IdempotencyScope is who idempotency keys belong to, such as every key of one account.
	// Empty means the client's ID.
	IdempotencyScope string
}

// HasScope reports whether the client was granted scope.
func (c *ApiClient) HasScope(scope string) bool {
	for _, granted := range c.Scopes {
		prefix, wildcard := strings.CutSuffix(granted, "*")
		if granted == "*" || granted == scope || wildcard && strings.HasSuffix(prefix, ":") && strings.HasPrefix(scope, prefix) {
			return true
		}
	}

	return false
}

// Client returns the client a request was authenticated as, or nil for a guest.
func Client(ctx context.Context) *ApiClient {
	if state := stateOf(ctx); state != nil {
		return state.client
	}

	return nil
}

// ClientResolver is your own authentication: the client the request authenticates, or nil to try
// the package's API keys and then treat the request as a guest's.
type ClientResolver func(r *web.Request) (*ApiClient, error)

// resolveClient resolves the request's client: the application's resolver, then the API keys.
func (f *FusionStack) resolveClient(r *web.Request) (*ApiClient, error) {
	if !f.config.Auth {
		return nil, nil
	}
	if resolve := f.config.ClientResolver; resolve != nil {
		if client, err := resolve(r); client != nil || err != nil {
			return client, err
		}
	}
	token := r.BearerToken()
	if !f.config.APIKeys || keyTurnedAway(token, f.production, f.config.TestKeysInProduction) {
		return nil, nil
	}
	key, err := FindAPIKey(r, token)
	if key == nil || err != nil {
		return nil, err
	}
	if err := touchAPIKey(r, key.ID); err != nil {
		return nil, err
	}

	return key.Client(), nil
}

// RequiresScope is route middleware that requires the client to have a scope, as
// #[RequiresScope] does in PHP. Guests get a 401 unauthenticated, and clients without the scope a
// 403 insufficient_scope:
//
//	route.Post("/orders/{order}/cancel", cancel).Middleware(fusionstack.RequiresScope{Scope: "orders:write"})
//
// It goes inside the Fusion Stack middleware.
type RequiresScope struct {
	// Scope is the scope, such as orders:write.
	Scope string
	// Description says what the scope allows, for the docs.
	Description string
}

// Handle turns away guests and clients without the scope.
func (s RequiresScope) Handle(r *web.Request, next web.Next) *web.Response {
	var failure *Error
	switch client := Client(r); {
	case client == nil:
		failure = NewError(CodeUnauthenticated, "Authenticate to use this endpoint.")
	case !client.HasScope(s.Scope):
		failure = NewError(CodeInsufficientScope, "This request needs the ["+s.Scope+"] scope.").
			Meta("required_scope", s.Scope)
	default:
		return next(r)
	}
	// PHP checks scopes before it looks at an idempotency key, so the error is not kept for replays.
	if state := stateOf(r.Context()); state != nil {
		state.scopeDenied = true
	}

	return web.Fail(failure)
}

// API keys live in the api_keys table, as the PHP package's ApiKey model keeps them: only a
// SHA-256 hash of each key is stored, with its prefix and last four characters to recognise it.
// A key works until it is revoked or reaches its expiry. An fs_test_ key is for development and
// staging: production turns it away unless Config.TestKeysInProduction is on.

const (
	// LiveKeyPrefix starts live keys.
	LiveKeyPrefix = "fs_live_"
	// TestKeyPrefix starts test keys.
	TestKeyPrefix = "fs_test_"
)

// APIKey is a key from the api_keys table.
type APIKey struct {
	ID            int64
	Name          string
	Prefix        string
	Hint          string
	Scopes        *string
	Version       *string
	RateLimitTier *string
	// ExpiresAt is when the key stops working, or nil for a key that never expires.
	ExpiresAt *time.Time
}

// GrantedScopes returns the key's granted scopes.
func (k *APIKey) GrantedScopes() []string {
	var scopes []string
	if k.Scopes != nil {
		_ = json.Unmarshal([]byte(*k.Scopes), &scopes)
	}

	return scopes
}

// Client returns the client the key authenticates.
func (k *APIKey) Client() *ApiClient {
	client := &ApiClient{ID: "api_key:" + strconv.FormatInt(k.ID, 10), Scopes: k.GrantedScopes()}
	if k.Version != nil {
		client.Version = *k.Version
	}
	if k.RateLimitTier != nil {
		client.RateLimitTier = *k.RateLimitTier
	}

	return client
}

// IssueKey is what a new key is for.
type IssueKey struct {
	Name   string
	Scopes []string
	// Version pins the key. Pin new keys to the latest version, so later breaking changes never
	// reach them until they are upgraded, as PHP's ApiKey::issue does.
	Version       string
	RateLimitTier string
	// ExpiresAt is when the key stops working, or zero for a key that never expires.
	ExpiresAt time.Time
	Test      bool
}

// IssueAPIKey creates a key and returns its ID and plain-text value, which is not stored.
func IssueAPIKey(ctx context.Context, issue IssueKey) (int64, string, error) {
	prefix := LiveKeyPrefix
	if issue.Test {
		prefix = TestKeyPrefix
	}
	plain := prefix + str.Random(40)
	id, err := InsertAPIKey(ctx, plain, issue)

	return id, plain, err
}

// InsertAPIKey stores a key with a value you chose, such as fixed keys in a seeder.
func InsertAPIKey(ctx context.Context, plain string, issue IssueKey) (int64, error) {
	prefix := LiveKeyPrefix
	if strings.HasPrefix(plain, TestKeyPrefix) {
		prefix = TestKeyPrefix
	}
	scopes, err := json.Marshal(append([]string{}, issue.Scopes...))
	if err != nil {
		return 0, err
	}
	hint := plain[max(0, len(plain)-4):]
	now := time.Now().UTC()

	return db.Table("api_keys").InsertGetID(ctx, db.Values{
		"name": issue.Name, "prefix": prefix, "hint": hint, "token_hash": hashKey(plain),
		"scopes": string(scopes), "version": nullable(issue.Version), "rate_limit_tier": nullable(issue.RateLimitTier),
		"expires_at": nullableTime(issue.ExpiresAt), "created_at": now, "updated_at": now,
	})
}

// FindAPIKey returns the key with this plain-text value, or nil when there is none or it is
// revoked or expired. Values without a key prefix are not looked up, so other bearer tokens cost
// no query.
func FindAPIKey(ctx context.Context, token string) (*APIKey, error) {
	if !strings.HasPrefix(token, LiveKeyPrefix) && !strings.HasPrefix(token, TestKeyPrefix) {
		return nil, nil
	}
	key, err := db.Table("api_keys").
		Select("id", "name", "prefix", "hint", "scopes", "version", "rate_limit_tier", "expires_at").
		WhereEq("token_hash", hashKey(token)).
		WhereNull("revoked_at").
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("expires_at").OrWhere("expires_at", ">", time.Now().UTC())
		}).
		First[APIKey](ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &key, nil
}

// RevokeAPIKey revokes a key, so it no longer authenticates.
func RevokeAPIKey(ctx context.Context, id int64) error {
	_, err := db.Table("api_keys").WhereEq("id", id).Update(ctx, db.Values{"revoked_at": time.Now().UTC()})

	return err
}

// PinAPIKey pins a key to a version, such as when its owner upgrades. An empty version follows
// the default.
func PinAPIKey(ctx context.Context, id int64, version string) error {
	_, err := db.Table("api_keys").WhereEq("id", id).Update(ctx, db.Values{"version": nullable(version)})

	return err
}

// touchAPIKey records a use, at most once a minute so busy keys do not write on every request.
func touchAPIKey(ctx context.Context, id int64) error {
	now := time.Now().UTC()
	_, err := db.Table("api_keys").WhereEq("id", id).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("last_used_at").OrWhere("last_used_at", "<", now.Add(-time.Minute))
		}).
		Update(ctx, db.Values{"last_used_at": now})

	return err
}

// keyTurnedAway reports whether a key is turned away before it is looked up: a test key in
// production, unless the application allows them. Test keys are for development and staging,
// where they are easiest to leak, as in the PHP package.
func keyTurnedAway(token string, production, allowed bool) bool {
	return production && !allowed && strings.HasPrefix(token, TestKeyPrefix)
}

// hashKey is the SHA-256 hash the table keeps of a key.
func hashKey(plain string) string {
	sum := sha256.Sum256([]byte(plain))

	return hex.EncodeToString(sum[:])
}

// apiKeysMigration creates the api_keys table, as the PHP package's migration does.
var apiKeysMigration = db.Migration{
	Name: "2026_11_30_000000_create_api_keys_table",
	Run: func(ctx context.Context) error {
		return schema.Create(ctx, "api_keys", func(table *schema.Blueprint) {
			table.ID()
			table.String("name")
			// fs_live_ or fs_test_, and the key's last four characters, to recognise a key without
			// storing it. Only a SHA-256 hash of the whole key is kept.
			table.String("prefix").Length(16)
			table.String("hint").Length(4)
			table.Char("token_hash").Length(64).Unique()
			table.JSON("scopes").Nullable()
			table.String("version").Nullable()
			table.String("rate_limit_tier").Nullable()
			table.NullableMorphs("owner")
			table.Timestamp("last_used_at").Nullable()
			table.Timestamp("revoked_at").Nullable()
			// When the key stops working by itself. Null never expires.
			table.Timestamp("expires_at").Nullable()
			table.Timestamps()
		})
	},
}

func nullable(text string) any {
	if text == "" {
		return nil
	}

	return text
}

func nullableTime(moment time.Time) any {
	if moment.IsZero() {
		return nil
	}

	return moment.UTC()
}
