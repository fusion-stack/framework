package fusionstack

import (
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPublicAddressesAreToldFromPrivateOnes(t *testing.T) {
	// The list every package checks, from spec/webhook-addresses.json.
	raw, err := os.ReadFile("testdata/webhook-addresses.json")
	if err != nil {
		t.Fatal(err)
	}
	var addresses struct{ Public, Private []string }
	if err := json.Unmarshal(raw, &addresses); err != nil {
		t.Fatal(err)
	}
	if len(addresses.Public) <= 5 || len(addresses.Private) <= 20 {
		t.Fatalf("the fixture has %d public and %d private addresses", len(addresses.Public), len(addresses.Private))
	}
	for list, want := range map[*[]string]bool{&addresses.Public: true, &addresses.Private: false} {
		for _, text := range *list {
			address, err := netip.ParseAddr(text)
			if err != nil {
				t.Errorf("%s: %v", text, err)

				continue
			}
			if IsPublicAddress(address) != want {
				t.Errorf("IsPublicAddress(%s) = %v", text, !want)
			}
		}
	}
}

func TestDeliveriesConnectOnlyToPublicAddressesTheyChecked(t *testing.T) {
	ctx := context.Background()
	never := func(context.Context, string) []netip.Addr {
		t.Fatal("an IP address is looked up")

		return nil
	}
	private := func(host string) string {
		return "The endpoint's host [" + host + "] is not on the public internet, so the webhook was not sent."
	}
	for url, host := range map[string]string{
		"http://127.0.0.1:9/hooks":                "127.0.0.1",
		"http://[::1]:9/hooks":                    "::1",
		"http://[::ffff:127.0.0.1]/hooks":         "::ffff:127.0.0.1",
		"http://169.254.169.254/latest/meta-data": "169.254.169.254",
		"https://10.0.0.5/hooks":                  "10.0.0.5",
	} {
		if got := destinationOf(ctx, url, never); got.refused != private(host) {
			t.Errorf("%s: %+v", url, got)
		}
	}
	if got := destinationOf(ctx, "https://93.184.216.34/hooks", never); got.refused != "" || got.unreachable != "" || got.pinned != nil {
		t.Errorf("a public address is not sent to directly: %+v", got)
	}

	public := []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("2606:4700:4700::1111")}
	resolves := func(addresses ...netip.Addr) func(context.Context, string) []netip.Addr {
		return func(_ context.Context, host string) []netip.Addr {
			if host != "hooks.example.com" {
				t.Errorf("looked up %s", host)
			}

			return addresses
		}
	}
	if got := destinationOf(ctx, "https://hooks.example.com/orders", resolves(public...)); len(got.pinned) != 2 || got.unreachable != "" {
		t.Errorf("a name with public addresses is not pinned to them: %+v", got)
	}
	// A name that resolves to a private address among public ones, or to nothing, is refused.
	if got := destinationOf(ctx, "https://hooks.example.com/orders", resolves(public[0], netip.MustParseAddr("10.0.0.5"))); got.unreachable != private("hooks.example.com") {
		t.Errorf("a name with a private address: %+v", got)
	}
	if got := destinationOf(ctx, "https://hooks.example.com/orders", resolves()); !strings.Contains(got.unreachable, "could not be resolved") {
		t.Errorf("a name without addresses: %+v", got)
	}
}

func TestWebhookSignaturesVerifyWithinTheTolerance(t *testing.T) {
	header := SignWebhook(`{"a":1}`, "whsec_x", 1_000)
	if !strings.HasPrefix(header, "t=1000,v1=") {
		t.Fatalf("signed %s", header)
	}
	at := func(seconds int64) time.Time { return time.Unix(seconds, 0) }
	for name, c := range map[string]struct {
		body, header, secret string
		now                  int64
		want                 bool
	}{
		"within the tolerance":    {`{"a":1}`, header, "whsec_x", 1_300, true},
		"past the tolerance":      {`{"a":1}`, header, "whsec_x", 1_301, false},
		"before it, past it":      {`{"a":1}`, header, "whsec_x", 699, false},
		"another body":            {`{"a":2}`, header, "whsec_x", 1_000, false},
		"another secret":          {`{"a":1}`, header, "whsec_y", 1_000, false},
		"no header":               {`{"a":1}`, "", "whsec_x", 1_000, false},
		"an older secret as well": {`{"a":1}`, header + "," + strings.SplitN(SignWebhook(`{"a":1}`, "whsec_old", 1_000), ",", 2)[1], "whsec_old", 1_000, true},
	} {
		if got := VerifyWebhook(c.body, c.header, c.secret, 300*time.Second, at(c.now)); got != c.want {
			t.Errorf("%s: VerifyWebhook = %v", name, got)
		}
	}
}

func TestWebhookSignaturesMatchPHPHashHMAC(t *testing.T) {
	// php -r 'echo hash_hmac("sha256", "1700000000.{}", "whsec_test");'
	if got := SignWebhook("{}", "whsec_test", 1_700_000_000); got != "t=1700000000,v1=35495024f4ef3f94e5a93e22221544c4b75e9a42300cd965ab81cb85cd994e91" {
		t.Fatalf("signed %s", got)
	}
}
