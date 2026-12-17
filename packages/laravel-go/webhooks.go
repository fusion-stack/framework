package fusionstack

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/str"

	"github.com/fusion-stack/laravel-go/document"
)

// Webhooks, as the PHP package sends them: endpoints subscribe to event types (with patterns such
// as order.*) and are pinned to a version, events are recorded as one delivery per subscribed
// endpoint, and a queued job posts each delivery, signed with the endpoint's secret, in the
// endpoint's version. Failed deliveries are retried after the configured delays, and an endpoint
// whose deliveries fail too many times in a row is disabled.
//
// Receivers check Webhook-Signature with VerifyWebhook; it is t=<unix time>,v1=<hex>, where the
// hex is an HMAC-SHA256 of <unix time>.<body> with the endpoint's secret.
//
// An endpoint's URL may come from a user, so a delivery is only sent to an address on the public
// internet (IsPublicAddress) and redirects are not followed, unless
// Webhooks.AllowPrivateAddresses allows it.

const (
	// WebhookSignatureHeader carries a delivery's signature.
	WebhookSignatureHeader = "Webhook-Signature"
	// WebhookSecretPrefix starts endpoint secrets.
	WebhookSecretPrefix = "whsec_"

	// DeliveryPending is a delivery waiting for its first or next attempt.
	DeliveryPending = "pending"
	// DeliveryDelivered is a delivery the endpoint accepted.
	DeliveryDelivered = "delivered"
	// DeliveryFailed is a delivery that ran out of attempts.
	DeliveryFailed = "failed"
)

// Webhooks is api.webhooks in the PHP package.
type Webhooks struct {
	// Enabled adds the webhook tables' migration and the delivery job. On by default; it needs a
	// database.
	Enabled bool
	// Connection and Queue are where delivery jobs go, or the defaults when empty.
	Connection, Queue string
	// Timeout is how long a delivery waits for the endpoint, 10 seconds by default.
	Timeout time.Duration
	// Backoff is the wait before each retry of a failed delivery. A delivery that fails once more
	// than it has waits fails for good.
	Backoff []time.Duration
	// DisableAfter disables an endpoint after this many deliveries in a row fail for good, 5 by
	// default. 0 never disables one.
	DisableAfter int
	// AllowPrivateAddresses sends deliveries to addresses that are not on the public internet,
	// such as a receiver on the same machine. Off by default.
	AllowPrivateAddresses bool
}

// SignWebhook returns the signature of body with secret, made at timestamp (unix seconds).
func SignWebhook(body, secret string, timestamp int64) string {
	return fmt.Sprintf("t=%d,v1=%s", timestamp, webhookHash(body, secret, timestamp))
}

// VerifyWebhook reports whether header is a valid signature of body with secret, made within
// tolerance of now. Any of several v1 signatures may match, so a sender can sign with an old and a
// new secret while receivers switch.
func VerifyWebhook(body, header, secret string, tolerance time.Duration, now time.Time) bool {
	timestamp := int64(-1)
	var signatures []string
	for part := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch {
		case key == "t" && value != "" && strings.Trim(value, "0123456789") == "":
			timestamp, _ = strconv.ParseInt(value, 10, 64)
		case key == "v1" && value != "":
			signatures = append(signatures, value)
		}
	}
	if timestamp < 0 || now.Sub(time.Unix(timestamp, 0)).Abs() > tolerance {
		return false
	}
	expected := []byte(webhookHash(body, secret, timestamp))
	for _, signature := range signatures {
		if subtle.ConstantTimeCompare(expected, []byte(signature)) == 1 {
			return true
		}
	}

	return false
}

func webhookHash(body, secret string, timestamp int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", timestamp, body)

	return hex.EncodeToString(mac.Sum(nil))
}

// IsPublicAddress reports whether an IP address is on the public internet: globally reachable,
// as RFC 6890 lists them, which leaves out loopback, private networks and link-local addresses
// such as a cloud metadata service's. A NAT64 address counts as the IPv4 address it carries, which
// is where it connects. The same addresses as the PHP package's PublicAddressHandler::isPublic.
func IsPublicAddress(address netip.Addr) bool {
	if address.Is4() {
		return isPublicV4(address.As4())
	}
	b := address.As16()
	segment := func(i int) uint16 { return uint16(b[2*i])<<8 | uint16(b[2*i+1]) }
	zero := func(from, to int) bool {
		for i := from; i < to; i++ {
			if segment(i) != 0 {
				return false
			}
		}

		return true
	}
	// 64:ff9b::/96 carries an IPv4 address in its last four bytes; the rest of 64:ff9b::/32, such
	// as 64:ff9b:1::/48, is for local use.
	if segment(0) == 0x64 && segment(1) == 0xff9b {
		return zero(2, 6) && isPublicV4([4]byte{b[12], b[13], b[14], b[15]})
	}
	special := address.IsUnspecified() || address.IsLoopback() ||
		// IPv4-mapped addresses.
		zero(0, 5) && segment(5) == 0xffff ||
		segment(0) == 0x100 && zero(1, 4) ||
		// IETF protocol assignments (2001::/23), documentation and 6to4.
		segment(0) == 0x2001 && segment(1) <= 0x1ff ||
		segment(0) == 0x2001 && segment(1) == 0xdb8 ||
		segment(0) == 0x2002 ||
		// Unique local and link-local.
		segment(0)&0xfe00 == 0xfc00 ||
		segment(0)&0xffc0 == 0xfe80

	return !special
}

func isPublicV4(octets [4]byte) bool {
	a, b, c := octets[0], octets[1], octets[2]
	special := a == 0 || a == 10 ||
		a == 100 && b >= 64 && b <= 127 ||
		a == 127 ||
		a == 169 && b == 254 ||
		a == 172 && b >= 16 && b <= 31 ||
		a == 192 && b == 0 && (c == 0 || c == 2) ||
		a == 192 && b == 168 ||
		a == 198 && (b == 18 || b == 19) ||
		a == 198 && b == 51 && c == 100 ||
		a == 203 && b == 0 && c == 113 ||
		a >= 240

	return !special
}

// WebhookEvent is an event to send to the endpoints that subscribe to its type.
type WebhookEvent struct {
	// Type is the event type, such as order.created.
	Type string
	// Document is a JSON:API document whose data and included the event carries, such as one
	// from ApiQuery.Document.
	Document *document.Object
	// OwnerType and OwnerID send the event only to one owner's endpoints, such as the order's
	// team, by its morph type and ID. Without an owner, every subscribed endpoint gets it.
	OwnerType string
	OwnerID   int64
}

// Dispatch records a delivery for each active endpoint that subscribes to the event, and queues
// them. It returns the deliveries' IDs.
func (e WebhookEvent) Dispatch(ctx context.Context) ([]int64, error) {
	query := db.Table("webhook_endpoints").Select("id", "events").WhereEq("active", true)
	if e.OwnerType != "" {
		query = query.WhereEq("owner_type", e.OwnerType).WhereEq("owner_id", e.OwnerID)
	}
	endpoints, err := query.Get[struct {
		ID     int64  `db:"id"`
		Events string `db:"events"`
	}](ctx)
	if err != nil {
		return nil, err
	}
	var subscribed []int64
	for _, endpoint := range endpoints {
		var patterns []string
		_ = json.Unmarshal([]byte(endpoint.Events), &patterns)
		for _, pattern := range patterns {
			if glob(pattern, e.Type) {
				subscribed = append(subscribed, endpoint.ID)

				break
			}
		}
	}
	if len(subscribed) == 0 {
		return nil, nil
	}

	eventID := "evt_" + newULID()
	payload := document.NewObject("id", eventID, "type", e.Type, "created_at", date.Now(ctx).UTC().Format("2006-01-02T15:04:05-07:00"))
	for _, member := range []string{"data", "included"} {
		if e.Document == nil {
			break
		}
		if value, ok := e.Document.Get(member); ok && value != nil {
			payload.Set(member, value)
		}
	}
	body, err := document.Encode(payload)
	if err != nil {
		return nil, err
	}

	settings := laravel.ServicesOf[*FusionStack](ctx).config.Webhooks
	deliveries := make([]int64, 0, len(subscribed))
	for _, endpoint := range subscribed {
		now := time.Now().UTC()
		id, err := db.Table("webhook_deliveries").InsertGetID(ctx, db.Values{
			"webhook_endpoint_id": endpoint, "event_id": eventID, "event_type": e.Type, "payload": string(body),
			"status": DeliveryPending, "attempts": 0, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return deliveries, err
		}
		dispatch := &queue.PendingDispatch{}
		if settings.Connection != "" {
			dispatch = dispatch.OnConnection(settings.Connection)
		}
		if settings.Queue != "" {
			dispatch = dispatch.OnQueue(settings.Queue)
		}
		if _, err := dispatch.Dispatch(ctx, DeliverWebhook{DeliveryID: id}); err != nil {
			return deliveries, err
		}
		deliveries = append(deliveries, id)
	}

	return deliveries, nil
}

// RegisterWebhookEndpoint registers an endpoint with a new secret, subscribed to events (such as
// order.*). It is pinned to version, or to the latest version when that is empty and versioning
// is on, so later breaking changes never reach it until it is upgraded. It returns its ID.
func RegisterWebhookEndpoint(ctx context.Context, url string, events []string, version, description string) (int64, error) {
	if reg := laravel.ServicesOf[*FusionStack](ctx).registry; version == "" && reg != nil {
		version = reg.latest.String()
	}
	secret, err := crypt.EncryptString(ctx, newWebhookSecret())
	if err != nil {
		return 0, err
	}
	encoded, err := json.Marshal(append([]string{}, events...))
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()

	return db.Table("webhook_endpoints").InsertGetID(ctx, db.Values{
		"url": url, "description": nullable(description), "secret": secret, "events": string(encoded),
		"version": nullable(version), "active": true, "consecutive_failures": 0, "created_at": now, "updated_at": now,
	})
}

func newWebhookSecret() string {
	return WebhookSecretPrefix + str.Random(32)
}

// WebhookSecret returns an endpoint's secret, for a receiver that checks signatures.
func WebhookSecret(ctx context.Context, endpoint int64) (string, error) {
	row, err := db.Table("webhook_endpoints").Select("secret").WhereEq("id", endpoint).First[struct {
		Secret string `db:"secret"`
	}](ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return "", fmt.Errorf("fusionstack: no webhook endpoint [%d]", endpoint)
	}
	if err != nil {
		return "", err
	}

	return crypt.DecryptString(ctx, row.Secret)
}

// RotateWebhookSecret replaces an endpoint's secret, such as after a leak, and returns the new
// one. Receivers must switch to it.
func RotateWebhookSecret(ctx context.Context, endpoint int64) (string, error) {
	secret := newWebhookSecret()
	encrypted, err := crypt.EncryptString(ctx, secret)
	if err != nil {
		return "", err
	}
	_, err = db.Table("webhook_endpoints").WhereEq("id", endpoint).
		Update(ctx, db.Values{"secret": encrypted, "updated_at": time.Now().UTC()})

	return secret, err
}

// EnableWebhookEndpoint turns an endpoint back on, such as after it was disabled for failing, with
// a clean slate.
func EnableWebhookEndpoint(ctx context.Context, endpoint int64) error {
	_, err := db.Table("webhook_endpoints").WhereEq("id", endpoint).Update(ctx, db.Values{
		"active": true, "consecutive_failures": 0, "disabled_at": nil, "updated_at": time.Now().UTC(),
	})

	return err
}

// DeliverWebhook is the queued job that posts one delivery to its endpoint.
type DeliverWebhook struct {
	DeliveryID int64
}

// JobName keeps the job's name stable on the queue.
func (DeliverWebhook) JobName() string { return "fusion-stack.deliver-webhook" }

// JobOptions allows as many attempts as a week of releases may need: retries come from
// Webhooks.Backoff and the delivery's own attempt count.
func (DeliverWebhook) JobOptions() queue.Options { return queue.Options{RetryFor: 7 * 24 * time.Hour} }

type webhookDelivery struct {
	EndpointID int64  `db:"webhook_endpoint_id"`
	EventID    string `db:"event_id"`
	EventType  string `db:"event_type"`
	Payload    string `db:"payload"`
	Status     string `db:"status"`
	Attempts   int    `db:"attempts"`
}

type webhookEndpoint struct {
	URL                 string  `db:"url"`
	Secret              string  `db:"secret"`
	Version             *string `db:"version"`
	Active              bool    `db:"active"`
	ConsecutiveFailures int     `db:"consecutive_failures"`
}

// Handle posts the delivery, records how it went, and releases the job for a retry when the
// delivery failed and has retries left.
func (j DeliverWebhook) Handle(ctx context.Context) error {
	delivery, err := db.Table("webhook_deliveries").WhereEq("id", j.DeliveryID).First[webhookDelivery](ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing || err == nil && delivery.Status == DeliveryDelivered {
		return nil
	}
	if err != nil {
		return err
	}
	endpoint, err := db.Table("webhook_endpoints").WhereEq("id", delivery.EndpointID).First[webhookEndpoint](ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return nil
	}
	if err != nil {
		return err
	}
	if !endpoint.Active {
		return updateDelivery(ctx, j.DeliveryID, db.Values{"status": DeliveryFailed, "error": "The endpoint is disabled.", "updated_at": time.Now().UTC()})
	}

	stack := laravel.ServicesOf[*FusionStack](ctx)
	settings := stack.config.Webhooks
	version := ""
	if endpoint.Version != nil {
		version = *endpoint.Version
	}
	body, err := stack.webhookPayload(ctx, delivery.Payload, version, delivery.EventType)
	if err != nil {
		return err
	}
	secret, err := crypt.DecryptString(ctx, endpoint.Secret)
	if err != nil {
		return err
	}

	started := time.Now()
	dest := destination{}
	if !settings.AllowPrivateAddresses {
		dest = destinationOf(ctx, endpoint.URL, lookupHost)
	}
	var status int
	var failure string
	if dest.refused != "" {
		failure = dest.refused
	} else {
		res, err := httpclient.Transport(dest.transport()).
			CheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }).
			Timeout(settings.Timeout).
			Header("Webhook-Id", delivery.EventID).
			Header(WebhookSignatureHeader, SignWebhook(body, secret, date.Now(ctx).Unix())).
			UserAgent("Fusion Stack Webhooks").
			Body([]byte(body), "application/json").
			Post(ctx, endpoint.URL)
		switch {
		case err != nil:
			failure = err.Error()
		case !res.Successful():
			status, failure = res.Status, fmt.Sprintf("The endpoint responded with %d.", res.Status)
		default:
			status = res.Status
		}
	}

	attempts := delivery.Attempts + 1
	// The sync connection runs jobs inline and cannot delay them, so it gets no retries.
	var retryIn time.Duration
	retry := failure != "" && queue.AttemptOf(ctx).Connection() != "sync" && attempts-1 < len(settings.Backoff)
	if retry {
		retryIn = settings.Backoff[attempts-1]
	}
	state := DeliveryDelivered
	switch {
	case retry:
		state = DeliveryPending
	case failure != "":
		state = DeliveryFailed
	}
	now := time.Now().UTC()
	values := db.Values{
		"status": state, "attempts": attempts, "response_status": nil, "duration_ms": time.Since(started).Milliseconds(),
		"error": nil, "delivered_at": nil, "updated_at": now,
	}
	if status != 0 {
		values["response_status"] = status
	}
	if failure != "" {
		values["error"] = string([]rune(failure)[:min(len([]rune(failure)), 1000)])
	} else {
		values["delivered_at"] = now
	}
	if err := updateDelivery(ctx, j.DeliveryID, values); err != nil {
		return err
	}

	switch {
	case failure == "":
		if endpoint.ConsecutiveFailures > 0 {
			_, err := db.Table("webhook_endpoints").WhereEq("id", delivery.EndpointID).Update(ctx, db.Values{"consecutive_failures": 0})

			return err
		}

		return nil
	case retry:
		return queue.Release(retryIn)
	}

	return countFailure(ctx, delivery.EndpointID, endpoint.ConsecutiveFailures+1, settings.DisableAfter)
}

func updateDelivery(ctx context.Context, id int64, values db.Values) error {
	_, err := db.Table("webhook_deliveries").WhereEq("id", id).Update(ctx, values)

	return err
}

// countFailure disables the endpoint when too many deliveries in a row have failed.
func countFailure(ctx context.Context, endpoint int64, failures, disableAfter int) error {
	values := db.Values{"consecutive_failures": failures}
	if disableAfter >= 1 && failures >= disableAfter {
		now := time.Now().UTC()
		values["active"], values["disabled_at"], values["updated_at"] = false, now, now
	}
	_, err := db.Table("webhook_endpoints").WhereEq("id", endpoint).Update(ctx, values)

	return err
}

// destination is where a delivery's request may connect, decided before it is sent so that it
// cannot reach what only the server can. The zero value is unchecked: private addresses are
// allowed, or the host is a public IP address.
type destination struct {
	// refused is why an IP address that is not public is refused: the request is not sent, faked
	// or not.
	refused string
	// unreachable is why a host name that resolved to nothing, or to an address that is not
	// public, cannot be reached: the request fails with it in place of connecting, and an HTTP
	// fake still answers it first.
	unreachable string
	// pinned are a host name's addresses, all public. The request connects only to them, so a
	// second DNS answer cannot move it somewhere else.
	pinned []netip.Addr
}

// destinationOf returns the destination for an endpoint's URL. lookup gives a host name's
// addresses.
func destinationOf(ctx context.Context, raw string, lookup func(ctx context.Context, host string) []netip.Addr) destination {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" {
		return destination{}
	}
	host := parsed.Hostname()
	private := fmt.Sprintf("The endpoint's host [%s] is not on the public internet, so the webhook was not sent.", host)
	if address, err := netip.ParseAddr(host); err == nil {
		if IsPublicAddress(address) {
			return destination{}
		}

		return destination{refused: private}
	}
	addresses := lookup(ctx, host)
	if len(addresses) == 0 {
		return destination{unreachable: fmt.Sprintf("The endpoint's host [%s] could not be resolved, so the webhook was not sent.", host)}
	}
	for _, address := range addresses {
		if !IsPublicAddress(address) {
			return destination{unreachable: private}
		}
	}

	return destination{pinned: addresses}
}

// lookupHost returns the system resolver's addresses for a host name, or none.
func lookupHost(ctx context.Context, host string) []netip.Addr {
	addresses, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	for i, address := range addresses {
		addresses[i] = address.Unmap()
	}

	return addresses
}

// transport keeps the request to the destination, without a proxy, which would connect for it.
func (d destination) transport() http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	switch {
	case d.unreachable != "":
		transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
			return nil, errors.New(d.unreachable)
		}
	case d.pinned != nil:
		transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			_, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			var last error
			for _, ip := range d.pinned {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				last = err
			}

			return nil, last
		}
	}

	return transport
}

// webhookPayload is the delivery's payload in the endpoint's version: data and included pass
// through the version changes newer than it, as a response would. Changes can target an event
// type as the route webhooks.order.created.
func (f *FusionStack) webhookPayload(ctx context.Context, stored, version, kind string) (string, error) {
	reg := f.registry
	if reg == nil {
		return stored, nil
	}
	decoded, err := document.Decode([]byte(stored))
	payload, ok := decoded.(*document.Object)
	if err != nil || !ok {
		return stored, nil
	}
	resolved, failure := reg.resolve(version, date.Now(ctx))
	if failure != nil {
		resolved = reg.defaults
	}
	doc, out := &document.Object{}, &document.Object{}
	for _, member := range payload.Members {
		if member.Name == "data" || member.Name == "included" {
			doc.Set(member.Name, member.Value)
		} else {
			out.Set(member.Name, member.Value)
		}
	}
	route := "webhooks." + kind
	types := document.Types(doc)
	changes := reg.changesAfter(resolved, "")
	for i := len(changes) - 1; i >= 0; i-- {
		if changes[i].TransformResponse != nil && appliesTo(changes[i], types, route) {
			changes[i].TransformResponse(doc)
		}
	}
	out.Set("api_version", resolved.String())
	for _, member := range doc.Members {
		out.Set(member.Name, member.Value)
	}
	body, err := document.Encode(out)

	return string(body), err
}

// webhooksMigration creates the webhook tables, as the PHP package's migration does.
var webhooksMigration = db.Migration{
	Name: "2026_11_30_000002_create_webhook_tables",
	Run: func(ctx context.Context) error {
		err := schema.Create(ctx, "webhook_endpoints", func(table *schema.Blueprint) {
			table.ID()
			table.String("url").Length(2048)
			table.String("description").Nullable()
			// Encrypted with the application key: it signs every delivery, so it must be readable.
			table.Text("secret")
			// Event types, with patterns such as order.*; * for every event.
			table.JSON("events")
			table.String("version").Nullable()
			table.Boolean("active").Default(true)
			// Deliveries that ran out of retries since the last success.
			table.Integer("consecutive_failures").Default(0)
			table.Timestamp("disabled_at").Nullable()
			table.NullableMorphs("owner")
			table.Timestamps()
		})
		if err != nil {
			return err
		}

		// One row per event and endpoint. The payload is kept in the latest version's shape and
		// transformed to the endpoint's version when it is sent.
		return schema.Create(ctx, "webhook_deliveries", func(table *schema.Blueprint) {
			table.ID()
			table.String("event_id")
			table.String("event_type")
			table.ForeignID("webhook_endpoint_id").Constrained().CascadeOnDelete()
			table.JSON("payload")
			table.String("status").Default(DeliveryPending)
			table.SmallInteger("attempts").Default(0)
			table.SmallInteger("response_status").Nullable()
			table.Integer("duration_ms").Nullable()
			table.Text("error").Nullable()
			table.Timestamp("delivered_at").Nullable()
			table.Timestamps()
			table.Unique("event_id", "webhook_endpoint_id")
			table.Index("webhook_endpoint_id", "created_at")
		})
	},
}
