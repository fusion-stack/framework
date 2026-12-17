// The Laravel Go playground: the same /v1 example API as the PHP playground in workbench/php,
// built with fusion-stack/laravel-go, so spec/conformance runs against both. Its data lives in
// memory, with the same structure as the PHP playground's seed data.
package main

import (
	"fmt"
	"net/http"
	"strconv"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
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
		Packages: []laravel.Package{stack},
		Routes: laravel.Routes{
			Health: "/up",
			// The PHP playground serves its API at /v1, not /api/v1.
			APIPrefix: "/v1",
			API: func(route *routing.Router, _ *config.Config) {
				route.Middleware(stack).Group(func(route *routing.Router) {
					route.Get("/customers/{customer}", customersShow)
					route.Get("/customers/{customer}/orders", customerOrders)
					route.Get("/orders/{order}", ordersShow)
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

type customer struct {
	ID       int
	FullName string
	Email    string
}

type order struct {
	ID         int
	CustomerID int
	Reference  string
	Status     string
	TotalCents int
	Currency   string
}

// The seed data: five customers with three orders each, order 1 shipped and order 2 pending, as
// in workbench/rust's seeders.
var customers, orders = seed()

func seed() ([]customer, []order) {
	names := [][2]string{
		{"Delores Crooks", "delores@example.org"},
		{"Marcus Webb", "marcus@example.org"},
		{"Priya Shah", "priya@example.org"},
		{"Tomasz Nowak", "tomasz@example.net"},
		{"Amara Okafor", "amara@example.com"},
	}
	statuses := []string{"pending", "paid", "shipped", "cancelled"}
	var cs []customer
	var os []order
	for i, name := range names {
		cs = append(cs, customer{ID: i + 1, FullName: name[0], Email: name[1]})
		for n := range 3 {
			number := i*3 + n
			status := statuses[number%len(statuses)]
			switch number {
			case 0:
				status = "shipped"
			case 1:
				status = "pending"
			}
			os = append(os, order{
				ID: number + 1, CustomerID: i + 1, Reference: "ORD-" + reference(number),
				Status: status, TotalCents: 500 + number*7919%49_500, Currency: "GBP",
			})
		}
	}

	return cs, os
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

func find[T any](items []T, r *web.Request, param string, id func(T) int) (T, error) {
	n, _ := strconv.Atoi(r.PathValue(param))
	for _, item := range items {
		if id(item) == n {
			return item, nil
		}
	}
	var zero T

	return zero, fusionstack.NotFound()
}

func findOrder(r *web.Request) (order, error) {
	return find(orders, r, "order", func(o order) int { return o.ID })
}

func customerResource(c customer) *document.Object {
	return document.NewObject("id", strconv.Itoa(c.ID), "type", "customers", "attributes",
		document.NewObject("full_name", c.FullName, "email", c.Email))
}

func orderResource(o order) *document.Object {
	return document.NewObject("id", strconv.Itoa(o.ID), "type", "orders", "attributes",
		document.NewObject("reference", o.Reference, "status", o.Status, "total_cents", o.TotalCents, "currency", o.Currency))
}

func jsonAPI(value any) *web.Response {
	return web.JSON(document.NewObject("data", value)).WithHeader("Content-Type", fusionstack.ContentType)
}

func customersShow(r *web.Request) *web.Response {
	c, err := find(customers, r, "customer", func(c customer) int { return c.ID })
	if err != nil {
		return web.Fail(err)
	}

	return jsonAPI(customerResource(c))
}

func customerOrders(r *web.Request) *web.Response {
	c, err := find(customers, r, "customer", func(c customer) int { return c.ID })
	if err != nil {
		return web.Fail(err)
	}
	data := []any{}
	for _, o := range orders {
		if o.CustomerID == c.ID {
			data = append(data, orderResource(o))
		}
	}

	return jsonAPI(data)
}

func ordersShow(r *web.Request) *web.Response {
	o, err := findOrder(r)
	if err != nil {
		return web.Fail(err)
	}

	return jsonAPI(orderResource(o))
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
