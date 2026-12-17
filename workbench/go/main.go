// The Laravel Go playground: the same /v1 example API as the PHP playground in workbench/php,
// built with fusion-stack/laravel-go, so spec/conformance runs against both. Its SQLite database
// holds the same structure as the PHP playground's seed data.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	fusionstack "github.com/fusion-stack/laravel-go"
	"github.com/fusion-stack/laravel-go/document"
)

func main() {
	laravel.Run(options())
}

func options() laravel.Options {
	stack := fusionstack.New(func(cfg *fusionstack.Config) {
		cfg.Resources = resources()
		// The seeded keys are test keys with fixed values, which work wherever the playground runs.
		cfg.TestKeysInProduction = true
		// The seeded webhook endpoints are the playground's own receiver, on localhost.
		cfg.Webhooks.AllowPrivateAddresses = true
		// Conformance runs and the request console send many guest requests from one address, so
		// guests get more than the default 60. Rate limiting itself is tried with the sandbox key.
		cfg.RateLimit.Tiers["guest"] = fusionstack.Tier{Limit: 1000, Per: time.Minute}
		cfg.RateLimit.Tiers["sandbox"] = fusionstack.Tier{Limit: 3, Per: time.Minute}
		cfg.Versioning = &fusionstack.Versioning{
			Latest:  "2026-11-30.atlas",
			Default: "2026-06-01",
			Versions: map[string][]fusionstack.VersionChange{
				"2026-06-01":       nil,
				"2026-11-30.atlas": atlas,
			},
			Retired: []string{"2025-12-01"},
			// Deprecation headers on every 2026-06-01 response, including requests without a header.
			Deprecated:      map[string]fusionstack.Deprecation{"2026-06-01": {Sunset: "2027-06-01"}},
			UpgradeGuideURL: "https://fusion-stack.dev/upgrading",
			ChangelogURL:    "https://fusion-stack.dev/changelog",
		}
	})

	return laravel.Options{
		Packages:   []laravel.Package{stack},
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: migrations,
		Seeders:    []laravel.Seeder{{Name: "playground", Run: seed}},
		Routes: laravel.Routes{
			Health: "/up",
			// The PHP playground serves its API at /v1, not /api/v1.
			APIPrefix: "/v1",
			// The playground's webhook receiver, and what it accepted.
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post("/webhooks/receiver/{endpoint}", webhookReceiver)
				route.Get("/webhooks", webhooksOverview)
			},
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(stack).Group(func(route *routing.Router) {
					route.Post("/whoami", whoami)
					route.Get("/customers", customersIndex).Middleware(fusionstack.CacheControl("private, max-age=10"))
					route.Post("/customers", customersStore)
					route.Get("/customers/{customer}", customersShow)
					route.Get("/customers/{customer}/orders", customerOrders)
					// Orders include their customer, so customer changes flush these too.
					route.Get("/orders", ordersIndex).
						Middleware(fusionstack.CacheResponse{TTL: time.Minute, Tags: []string{"orders", "customers"}})
					route.Post("/orders", ordersStore)
					route.Get("/order-statuses", orderStatuses)
					route.Get("/orders/{order}", ordersShow).Middleware(
						fusionstack.CacheControl("private, max-age=30"),
						fusionstack.CacheResponse{TTL: time.Minute, Tags: []string{"orders:{order}", "customers"}})
					route.Post("/orders/{order}/cancel", ordersCancel).Middleware(fusionstack.RequiresScope{
						Scope: "orders:write", Description: "Change orders, such as cancelling them.",
					})
					route.Post("/orders/{order}/resend-confirmation", resendConfirmation)
					route.Get("/orders/{order}/summary", orderSummary)
					route.Get("/orders/{order}/receipt", orderReceipt)
					route.Get("/orders/{order}/invoice", orderInvoice)
				})
			},
		},
	}
}

// atlas is 2026-11-30.atlas's changes, the same ones as workbench/php/app/Versioning.
var atlas = []fusionstack.VersionChange{
	{
		Description: "customer.name renamed to customer.full_name",
		Resources:   []string{"customers"},
		TransformRequest: func(doc *document.Object) {
			document.RenameAttribute(doc, []string{"customers"}, "name", "full_name")
		},
		TransformResponse: func(doc any) {
			document.RenameAttribute(doc, []string{"customers"}, "full_name", "name")
		},
	},
	{
		Description: "Added GET /v1/customers/{customer}/orders",
		AddedRoutes: []string{"GET /v1/customers/{customer}/orders"},
	},
	{
		Description:   "Removed GET /v1/orders/{order}/summary; use GET /v1/orders/{order}",
		RemovedRoutes: []string{"GET /v1/orders/{order}/summary"},
	},
	{
		Description:                "GET /v1/orders/{order}/receipt is unavailable to versions before 2026-11-30.atlas",
		UnavailableToOlderVersions: []string{"GET /v1/orders/{order}/receipt"},
	},
	{
		Description: "GET /v1/orders/{order}/invoice returns line items with tax instead of one amount",
		Legacy:      []fusionstack.LegacyRoute{{Route: "GET /v1/orders/{order}/invoice", Handler: legacyOrderInvoice}},
	},
}

// resources are the playground's JSON:API types, the same ones as workbench/rust's.
func resources() []*fusionstack.Resource {
	return []*fusionstack.Resource{
		fusionstack.NewResource("customers", "customers").
			Attribute("full_name", fusionstack.String).
			Attribute("email", fusionstack.String).
			Attribute("created_at", fusionstack.Timestamp).Nullable().
			HasMany("orders", "orders", "customer_id").
			Describe("full_name", "The customer's name as they gave it.").
			Describe("orders", "Orders the customer has placed, newest first."),
		fusionstack.NewResource("orders", "orders").
			Attribute("reference", fusionstack.String).
			Attribute("status", fusionstack.String).
			Attribute("total_cents", fusionstack.Integer).
			Attribute("currency", fusionstack.String).
			Attribute("created_at", fusionstack.Timestamp).Nullable().
			BelongsTo("customer", "customers", "customer_id").
			Describe("reference", "Shown to the customer on receipts and emails.").
			DescribeValues("status", "Where the order is in fulfilment.",
				[2]string{"pending", "Placed, awaiting payment"},
				[2]string{"paid", "Paid, not yet shipped"},
				[2]string{"shipped", "Handed to the courier"},
				[2]string{"cancelled", "Cancelled before shipping"}).
			Describe("total_cents", "The order total in the smallest unit of the currency.").
			Describe("currency", "An ISO 4217 currency code.").
			Describe("customer", "The customer who placed the order."),
	}
}

var orderFields = []string{"reference", "status", "total_cents", "currency", "created_at", "customer"}
var customerFields = []string{"full_name", "email", "created_at", "orders"}

// customers uses offset pagination with a total, to show the other pagination style.
var customers = fusionstack.NewQuery("customers").
	Includes("orders").
	Fields("customers", customerFields...).
	Fields("orders", orderFields...).
	Filter("email", "eq").
	Sorts("full_name", "created_at").
	Offset(true)

var orders = fusionstack.NewQuery("orders").
	Includes("customer").
	Fields("orders", orderFields...).
	Fields("customers", customerFields...).
	Filter("status", "eq", "in").
	Filter("total_cents", "gte", "lte", "gt", "lt").
	Filter("currency", "eq").
	// filter[search]=ada matches the order reference or the customer's name.
	FilterFunc("search", []string{"eq"}, func(query *db.Query, _, value string) *db.Query {
		named := db.Table("customers").Select("id").WhereContains("full_name", value)

		return query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereContains("orders.reference", value).OrWhereGroup(func(q *db.Query) *db.Query {
				return q.WhereIn("orders.customer_id", named)
			})
		})
	}).
	Describe("status", "pending, paid, shipped or cancelled.").
	Describe("search", "Matches part of the order reference or the customer's name.").
	Sorts("created_at", "total_cents", "reference").
	DefaultSort("-created_at")

var migrations = []db.Migration{{
	Name: "2026_11_30_000000_create_playground_tables",
	Run: func(ctx context.Context) error {
		err := schema.Create(ctx, "customers", func(table *schema.Blueprint) {
			table.ID()
			table.String("full_name")
			table.String("email").Unique()
			table.Timestamps()
		})
		if err != nil {
			return err
		}

		return schema.Create(ctx, "orders", func(table *schema.Blueprint) {
			table.ID()
			table.ForeignID("customer_id").Constrained()
			table.String("reference").Unique()
			table.String("status")
			table.Integer("total_cents")
			table.Char("currency").Length(3)
			table.Timestamps()
		})
	},
}}

// seed writes the same structure as workbench/php's DatabaseSeeder (five customers with three
// orders each, order 1 shipped and order 2 pending), with the fixed values workbench/rust uses.
func seed(ctx context.Context) error {
	names := [][2]string{
		{"Delores Crooks", "delores@example.org"},
		{"Marcus Webb", "marcus@example.org"},
		{"Priya Shah", "priya@example.org"},
		{"Tomasz Nowak", "tomasz@example.net"},
		{"Amara Okafor", "amara@example.com"},
	}
	statuses := []string{"pending", "paid", "shipped", "cancelled"}
	now := time.Now().UTC()
	for i, name := range names {
		customerID, err := db.Table("customers").InsertGetID(ctx, db.Values{
			"full_name": name[0], "email": name[1], "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		for n := range 3 {
			number := i*3 + n
			status := statuses[number%len(statuses)]
			switch number {
			case 0:
				status = "shipped"
			case 1:
				status = "pending"
			}
			err := db.Table("orders").Insert(ctx, db.Values{
				"customer_id": customerID, "reference": "ORD-" + reference(number), "status": status,
				"total_cents": 500 + number*7919%49_500, "currency": "GBP", "created_at": now, "updated_at": now,
			})
			if err != nil {
				return err
			}
		}
	}

	// Keys with fixed values for the request console. Real keys come from IssueAPIKey.
	for _, key := range []struct {
		plain string
		issue fusionstack.IssueKey
	}{
		{"fs_test_playground_read", fusionstack.IssueKey{Name: "Read only", Scopes: []string{"orders:read", "customers:read"}, Version: "2026-11-30.atlas"}},
		{"fs_test_playground_write", fusionstack.IssueKey{Name: "Read and write", Scopes: []string{"orders:*", "customers:*"}, Version: "2026-11-30.atlas"}},
		{"fs_test_playground_pinned", fusionstack.IssueKey{Name: "Pinned to 2026-06-01", Scopes: []string{"*"}, Version: "2026-06-01"}},
		{"fs_test_playground_sandbox", fusionstack.IssueKey{Name: "Sandbox tier: 3 requests a minute", Scopes: []string{"*"}, Version: "2026-11-30.atlas", RateLimitTier: "sandbox"}},
	} {
		key.issue.Test = true
		if _, err := fusionstack.InsertAPIKey(ctx, key.plain, key.issue); err != nil {
			return err
		}
	}

	// Endpoints on the playground's own receiver (/webhooks/receiver/{endpoint}), which checks
	// signatures. The queue is sync, so creating or cancelling an order delivers straight away.
	// They use localhost, the host Laravel trusts by default (APP_URL), not 127.0.0.1.
	base := "http://localhost:" + cmp.Or(os.Getenv("SERVER_PORT"), "8020")
	for i, endpoint := range []struct {
		events               []string
		version, description string
	}{
		{[]string{"order.*"}, "2026-11-30.atlas", "Latest version, every order event"},
		{[]string{"order.cancelled"}, "2026-06-01", "Pinned to 2026-06-01, cancellations only"},
	} {
		// The tables are fresh, so the endpoints are 1 and 2.
		url := fmt.Sprintf("%s/webhooks/receiver/%d", base, i+1)
		if _, err := fusionstack.RegisterWebhookEndpoint(ctx, url, endpoint.events, endpoint.version, endpoint.description); err != nil {
			return err
		}
	}

	return nil
}

// reference is the same reference workbench/rust's seeders give each order.
func reference(number int) string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	state := uint64(number+1) * 0x9E3779B97F4A7C15
	out := make([]byte, 8)
	for i := range out {
		state ^= state >> 29
		state *= 0xBF58476D1CE4E5B9
		out[i] = alphabet[state%uint64(len(alphabet))]
	}

	return string(out)
}

type order struct {
	ID         int64
	Reference  string
	Status     string
	TotalCents int64
}

func findOrder(r *web.Request) (order, error) {
	o, err := db.Table("orders").Select("id", "reference", "status", "total_cents").
		WhereEq("id", r.PathValue("order")).First[order](r)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return o, fusionstack.NotFound()
	}

	return o, err
}

func customersIndex(r *web.Request) *web.Response {
	return customers.Paginate(r)
}

func customersShow(r *web.Request) *web.Response {
	return customers.Find(r, r.PathValue("customer"))
}

func customerOrders(r *web.Request) *web.Response {
	id := r.PathValue("customer")
	exists, err := db.Table("customers").WhereEq("id", id).Exists(r)
	if err != nil {
		return web.Fail(err)
	}
	if !exists {
		return web.Fail(fusionstack.NotFound())
	}

	return orders.Scope(func(query *db.Query, _ *web.Request) *db.Query {
		return query.WhereEq("orders.customer_id", id)
	}).Paginate(r)
}

// created answers a successful create with 201 Created.
func created(res *web.Response) *web.Response {
	if res.Status == 0 || res.Status == http.StatusOK {
		res.Status = http.StatusCreated
	}

	return res
}

func customersStore(r *web.Request) *web.Response {
	var form struct {
		Data struct {
			Type       string `json:"type"`
			Attributes struct {
				FullName string `json:"full_name"`
				Email    string `json:"email"`
			} `json:"attributes"`
		} `json:"data"`
	}
	attributes := &form.Data.Attributes
	err := r.ValidateInto(&form,
		rule.Field(&form.Data.Type, rule.Required, rule.In("customers")),
		rule.Field(&attributes.FullName, rule.Required, rule.Max(255)),
		rule.Field(&attributes.Email, rule.Required, rule.Email, rule.Unique("customers", "email")),
	)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	id, err := db.Table("customers").InsertGetID(r, db.Values{
		"full_name": attributes.FullName, "email": attributes.Email, "created_at": now, "updated_at": now,
	})
	if err != nil {
		return web.Fail(err)
	}

	// The PHP playground's models flush their tags when they are saved.
	if err := fusionstack.FlushResponses(r, "customers", fmt.Sprintf("customers:%d", id)); err != nil {
		return web.Fail(err)
	}

	return created(customers.Find(r, id))
}

func ordersStore(r *web.Request) *web.Response {
	var form struct {
		Data struct {
			Type       string `json:"type"`
			Attributes struct {
				TotalCents int `json:"total_cents"`
				// Currency is untyped, as in PHP, so a number fails as not a string and by its length.
				Currency any `json:"currency"`
			} `json:"attributes"`
			Relationships struct {
				Customer struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				} `json:"customer"`
			} `json:"relationships"`
		} `json:"data"`
	}
	data := &form.Data
	err := r.ValidateInto(&form,
		rule.Field(&data.Type, rule.Required, rule.In("orders")),
		rule.Field(&data.Attributes.TotalCents, rule.Required, rule.Min(0)),
		rule.Field(&data.Attributes.Currency, rule.Required, rule.String,
			rule.Message(rule.Size(3), "The :attribute field must be 3 characters.")),
		rule.Field(&data.Relationships.Customer.Data.ID, rule.Required, rule.Exists("customers", "id")),
	)
	if err != nil {
		return web.Fail(err)
	}
	now := time.Now().UTC()
	id, err := db.Table("orders").InsertGetID(r, db.Values{
		"customer_id": data.Relationships.Customer.Data.ID, "reference": "ORD-" + strings.ToUpper(str.Random(8)),
		"status": "pending", "total_cents": data.Attributes.TotalCents, "currency": strings.ToUpper(data.Attributes.Currency.(string)),
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		return web.Fail(err)
	}

	if err := fusionstack.FlushResponses(r, "orders", fmt.Sprintf("orders:%d", id)); err != nil {
		return web.Fail(err)
	}
	if err := orderEvent(r, "order.created", id); err != nil {
		return web.Fail(err)
	}

	return created(orders.Find(r, id))
}

func ordersIndex(r *web.Request) *web.Response {
	return orders.Paginate(r)
}

func ordersShow(r *web.Request) *web.Response {
	return orders.Find(r, r.PathValue("order"))
}

// orderNotCancellable is the playground's own error code, alongside the package's.
type orderNotCancellable struct{}

func (orderNotCancellable) Code() string  { return "order_not_cancellable" }
func (orderNotCancellable) Status() int   { return http.StatusConflict }
func (orderNotCancellable) Title() string { return "Order cannot be cancelled" }
func (orderNotCancellable) Description() string {
	return "The order has shipped or was already cancelled, so it cannot be cancelled."
}

func ordersCancel(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}
	if o.Status != "pending" && o.Status != "paid" {
		return web.Fail(fusionstack.NewError(orderNotCancellable{},
			fmt.Sprintf("Order %s is %s, so it cannot be cancelled.", o.Reference, o.Status)))
	}
	_, err = db.Table("orders").WhereEq("id", o.ID).Update(r, db.Values{"status": "cancelled", "updated_at": time.Now().UTC()})
	if err == nil {
		err = fusionstack.FlushResponses(r, "orders", fmt.Sprintf("orders:%d", o.ID))
	}
	if err == nil {
		err = orderEvent(r, "order.cancelled", o.ID)
	}
	if err != nil {
		return web.Fail(err)
	}

	return orders.Find(r, o.ID)
}

// orderEvent sends a webhook event carrying the order and its customer.
func orderEvent(r *web.Request, kind string, id int64) error {
	doc, err := orders.Document(r, id, "customer")
	if err != nil {
		return err
	}
	_, err = fusionstack.WebhookEvent{Type: kind, Document: doc}.Dispatch(r)

	return err
}

// webhookReceiver checks a delivery's signature and keeps the latest 20 it accepted.
func webhookReceiver(r *web.Request) *web.Response {
	endpoint, _ := strconv.ParseInt(r.PathValue("endpoint"), 10, 64)
	secret, err := fusionstack.WebhookSecret(r, endpoint)
	if err != nil {
		return web.Fail(err)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return web.Fail(err)
	}
	if !fusionstack.VerifyWebhook(string(body), r.Header.Get(fusionstack.WebhookSignatureHeader), secret, 5*time.Minute, time.Now()) {
		return web.JSON(document.NewObject("message", "Invalid signature.")).WithStatus(http.StatusBadRequest)
	}
	decoded, _ := document.Decode(body)
	received, _, err := cache.Get[[]json.RawMessage](r, "playground.webhooks")
	if err != nil {
		return web.Fail(err)
	}
	entry, err := document.Encode(document.NewObject("endpoint", endpoint, "webhook_id", r.Header.Get("Webhook-Id"), "body", decoded))
	if err != nil {
		return web.Fail(err)
	}
	received = append([]json.RawMessage{entry}, received[:min(len(received), 19)]...)
	if err := cache.Put(r, "playground.webhooks", received, 3650*24*time.Hour); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}

type webhookEndpoint struct {
	ID                  int64           `db:"id" json:"id"`
	URL                 string          `db:"url" json:"url"`
	Description         *string         `db:"description" json:"description"`
	EventsText          string          `db:"events" json:"-"`
	Events              json.RawMessage `db:"-" json:"events"`
	Version             *string         `db:"version" json:"version"`
	Active              bool            `db:"active" json:"active"`
	ConsecutiveFailures int64           `db:"consecutive_failures" json:"consecutive_failures"`
}

// webhooksOverview returns the webhook endpoints, their latest deliveries, and what the receiver
// accepted.
func webhooksOverview(r *web.Request) *web.Response {
	endpoints, err := db.Table("webhook_endpoints").
		Select("id", "url", "description", "events", "version", "active", "consecutive_failures").
		OrderBy("id").Get[webhookEndpoint](r)
	if err != nil {
		return web.Fail(err)
	}
	for i := range endpoints {
		endpoints[i].Events = json.RawMessage(endpoints[i].EventsText)
	}
	deliveries, err := db.Table("webhook_deliveries").
		Select("id", "event_id", "event_type", "webhook_endpoint_id", "status", "attempts", "response_status", "duration_ms", "error").
		OrderByDesc("id").Limit(10).Get[struct {
		ID                int64   `db:"id" json:"id"`
		EventID           string  `db:"event_id" json:"event_id"`
		EventType         string  `db:"event_type" json:"event_type"`
		WebhookEndpointID int64   `db:"webhook_endpoint_id" json:"webhook_endpoint_id"`
		Status            string  `db:"status" json:"status"`
		Attempts          int64   `db:"attempts" json:"attempts"`
		ResponseStatus    *int64  `db:"response_status" json:"response_status"`
		DurationMS        *int64  `db:"duration_ms" json:"duration_ms"`
		Error             *string `db:"error" json:"error"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	received, _, err := cache.Get[[]json.RawMessage](r, "playground.webhooks")
	if err != nil {
		return web.Fail(err)
	}

	if received == nil {
		received = []json.RawMessage{}
	}

	return web.JSON(map[string]any{"endpoints": endpoints, "deliveries": deliveries, "received": received})
}

// whoami returns the client the request is authenticated as.
func whoami(r *web.Request) *web.Response {
	client := fusionstack.Client(r)
	if client == nil {
		return web.Fail(fusionstack.NewError(fusionstack.CodeUnauthenticated, "Authenticate to use this endpoint."))
	}

	return web.JSON(document.NewObject("client", client.ID))
}

// orderStatuses is reference data for clients to load once.
func orderStatuses(*web.Request) *web.Response {
	status := func(status, description string, cancellable bool) *document.Object {
		return document.NewObject("status", status, "description", description, "cancellable", cancellable)
	}

	return web.JSON(document.NewObject("data", []any{
		status("pending", "Placed, awaiting payment", true),
		status("paid", "Paid, not yet shipped", true),
		status("shipped", "Handed to the courier", false),
		status("cancelled", "Cancelled before shipping", false),
	}))
}

func resendConfirmation(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Email *string `json:"email"`
	}
	if err := r.ValidateInto(&form, rule.Field(&form.Email, rule.Email)); err != nil {
		return web.Fail(err)
	}
	to := "customer@example.test"
	if form.Email != nil {
		to = *form.Email
	}

	return web.JSON(document.NewObject("status", "queued", "to", to)).
		WithStatus(http.StatusAccepted).
		WithHeader("Location", fmt.Sprintf("%s/v1/orders/%d", r.Root(), o.ID))
}

func orderSummary(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(document.NewObject("reference", o.Reference, "total_cents", o.TotalCents))
}

func orderReceipt(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(document.NewObject("reference", o.Reference, "lines",
		[]any{document.NewObject("description", "Order total", "amount_cents", o.TotalCents)}))
}

func orderInvoice(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}
	net := o.TotalCents * 5 / 6

	return web.JSON(document.NewObject("reference", o.Reference, "lines",
		[]any{document.NewObject("description", "Order total", "net_cents", net, "tax_cents", o.TotalCents-net)},
		"served_by", "current route"))
}

// legacyOrderInvoice is GET /v1/orders/{order}/invoice as it was before 2026-11-30.atlas, frozen
// because the new invoice's line items cannot be turned back into the old single amount.
func legacyOrderInvoice(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(document.NewObject("reference", o.Reference, "amount_cents", o.TotalCents, "served_by", "legacy controller"))
}
