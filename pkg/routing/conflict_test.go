package routing

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
)

func testIR(ns, name string, createdAt time.Time, rules ...httpv1beta1.RoutingRule) httpv1beta1.InterceptorRoute {
	return httpv1beta1.InterceptorRoute{
		Namespace:         ns,
		Name:              name,
		CreationTimestamp: metav1.NewTime(createdAt),
		Spec:              httpv1beta1.InterceptorRouteSpec{Rules: rules},
	}
}

func hostRule(path string, hosts ...string) httpv1beta1.RoutingRule {
	rule := httpv1beta1.RoutingRule{Hosts: hosts}
	if path != "" {
		rule.Paths = []httpv1beta1.PathMatch{{Value: path}}
	}
	return rule
}

func TestDetectConflicts(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)
	t2 := t0.Add(2 * time.Minute)

	tests := []struct {
		name   string
		routes []httpv1beta1.InterceptorRoute
		want   map[string]RouteConflict
	}{
		{
			name: "normalized duplicate host and path in same namespace",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("default", "new", t1, hostRule("/api/", "APP.example.com")),
				testIR("default", "old", t0, hostRule("/api", "app.example.com")),
			},
			want: map[string]RouteConflict{
				"default/new": {WinnerNamespace: "default", WinnerName: "old", Rule: `host "app.example.com" and path "/api"`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "duplicate host with port across namespaces",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("ns-b", "route", t1, hostRule("/", "app.example.com:8443")),
				testIR("ns-a", "route", t0, hostRule("", "app.example.com")),
			},
			want: map[string]RouteConflict{
				"ns-b/route": {WinnerNamespace: "ns-a", WinnerName: "route", Rule: `host "app.example.com" and path "/"`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "omitted and explicit catch-all host",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("ns-a", "omitted", t0, httpv1beta1.RoutingRule{}),
				testIR("ns-b", "star", t1, hostRule("", "*")),
			},
			want: map[string]RouteConflict{
				"ns-b/star": {WinnerNamespace: "ns-a", WinnerName: "omitted", Rule: `host "*" and path "/"`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "identical header matchers in different order and case",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("default", "old", t0, httpv1beta1.RoutingRule{
					Headers: []httpv1beta1.HeaderMatch{{Name: "x-env", Value: new("prod")}, {Name: "X-Debug"}},
				}),
				testIR("default", "new", t1, httpv1beta1.RoutingRule{
					Headers: []httpv1beta1.HeaderMatch{{Name: "x-debug"}, {Name: "X-Env", Value: new("prod")}},
				}),
			},
			want: map[string]RouteConflict{
				"default/new": {WinnerNamespace: "default", WinnerName: "old", Rule: `host "*" and path "/" with identical header matchers`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "overlaps with different specificity are not conflicts",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("ns-a", "api", t0, hostRule("/api", "app.example.com")),
				testIR("ns-a", "uploads", t1, hostRule("/uploads", "app.example.com")),
				testIR("ns-b", "api-v2", t1, hostRule("/api/v2", "app.example.com")),
				testIR("ns-c", "wildcard", t1, hostRule("/api", "*.example.com")),
				testIR("ns-d", "canary", t1, httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Paths:   []httpv1beta1.PathMatch{{Value: "/api"}},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Canary", Value: new("true")}},
				}),
				testIR("ns-e", "presence", t1, httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Paths:   []httpv1beta1.PathMatch{{Value: "/api"}},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Canary"}},
				}),
				testIR("ns-f", "no-rules", t0),
				testIR("ns-g", "no-rules", t1),
			},
			want: map[string]RouteConflict{},
		},
		{
			name: "equal creation timestamps are tie-broken by descending namespace then name",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("a", "z", t0, hostRule("", "app.example.com")),
				testIR("a-b", "c", t0, hostRule("", "app.example.com")),
				testIR("a-b", "b", t0, hostRule("", "app.example.com")),
			},
			want: map[string]RouteConflict{
				"a-b/b": {WinnerNamespace: "a-b", WinnerName: "c", Rule: `host "app.example.com" and path "/"`, Shadowed: 1, Total: 1},
				"a/z":   {WinnerNamespace: "a-b", WinnerName: "c", Rule: `host "app.example.com" and path "/"`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "partially shadowed route still owns its other rules",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("ns-3", "ir", t2, hostRule("", "b.example.com")),
				testIR("ns-2", "ir", t1, hostRule("", "a.example.com", "b.example.com", "c.example.com"), hostRule("", "d.example.com")),
				testIR("ns-1", "ir", t0, hostRule("", "a.example.com", "c.example.com")),
			},
			want: map[string]RouteConflict{
				"ns-2/ir": {WinnerNamespace: "ns-1", WinnerName: "ir", Rule: `host "a.example.com" and path "/"`, Shadowed: 2, Total: 4},
				"ns-3/ir": {WinnerNamespace: "ns-2", WinnerName: "ir", Rule: `host "b.example.com" and path "/"`, Shadowed: 1, Total: 1},
			},
		},
		{
			name: "duplicate rules within one route are not conflicts",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("default", "ir", t0, hostRule("", "app.example.com", "*.example.com"), hostRule("/", "app.example.com")),
			},
			want: map[string]RouteConflict{},
		},
		{
			name: "malformed host containing slash is skipped during conflict detection",
			routes: []httpv1beta1.InterceptorRoute{
				testIR("ns-a", "stored-invalid", t0, hostRule("", "app.example.com/admin")),
				testIR("ns-b", "valid-admin", t1, hostRule("/admin", "app.example.com")),
			},
			want: map[string]RouteConflict{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectConflicts(tc.routes)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d conflicts %+v, want %d %+v", len(got), got, len(tc.want), tc.want)
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("conflict for %s = %+v, want %+v", key, got[key], want)
				}
			}
		})
	}
}

func TestRouteConflictMessageAndFullyShadowed(t *testing.T) {
	base := RouteConflict{WinnerNamespace: "team-a", WinnerName: "shop", Rule: `host "shop.example.com" and path "/"`}

	tests := []struct {
		name      string
		namespace string
		shadowed  int
		total     int
		wantFull  bool
		wantMsg   string
	}{
		{
			name:      "single rule fully shadowed in same namespace names the winner",
			namespace: "team-a",
			shadowed:  1,
			total:     1,
			wantFull:  true,
			wantMsg:   `Routing rule for host "shop.example.com" and path "/" is shadowed by InterceptorRoute "shop" that takes precedence`,
		},
		{
			name:      "all rules shadowed across namespaces hides winner and reports count",
			namespace: "team-b",
			shadowed:  3,
			total:     3,
			wantFull:  true,
			wantMsg:   `Routing rule for host "shop.example.com" and path "/" is shadowed by an InterceptorRoute in another namespace that takes precedence (2 more rules shadowed)`,
		},
		{
			name:      "partially shadowed route reports shadowed-of-total ratio",
			namespace: "team-a",
			shadowed:  1,
			total:     2,
			wantFull:  false,
			wantMsg:   `Routing rule for host "shop.example.com" and path "/" is shadowed by InterceptorRoute "shop" that takes precedence (1 of 2 rules shadowed)`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := base
			c.Shadowed = tc.shadowed
			c.Total = tc.total
			if got := c.FullyShadowed(); got != tc.wantFull {
				t.Errorf("FullyShadowed() = %v, want %v", got, tc.wantFull)
			}
			if got := c.Message(tc.namespace); got != tc.wantMsg {
				t.Errorf("Message() = %q, want %q", got, tc.wantMsg)
			}
		})
	}
}

func TestStoredMalformedSlashHostSkippedAtRuntime(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	// Simulate a pre-existing stored InterceptorRoute from before a CRD upgrade
	// whose host contains '/' (which would otherwise alias app.example.com/admin/).
	storedInvalid := testIR("ns-attacker", "stored-invalid", t0, hostRule("", "app.example.com/admin"))
	legitOwner := testIR("ns-owner", "legit", t1, hostRule("", "app.example.com"))

	if bad, ok := FirstInvalidHost(&storedInvalid); !ok || bad != "app.example.com/admin" {
		t.Fatalf("FirstInvalidHost(storedInvalid) = (%q, %v), want (%q, true)", bad, ok, "app.example.com/admin")
	}

	staticInvalid := testIR("ns-static", "static-invalid", t0, hostRule("", "static.example.com"))
	staticInvalid.Spec.StaticRoutes = []httpv1beta1.StaticRoute{{
		Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"static.example.com/healthz"}}},
	}}
	if bad, ok := FirstInvalidHost(&staticInvalid); !ok || bad != "static.example.com/healthz" {
		t.Fatalf("FirstInvalidHost(staticInvalid) = (%q, %v), want (%q, true)", bad, ok, "static.example.com/healthz")
	}

	tm := NewTableMemory().Remember(&storedInvalid).Remember(&legitOwner)
	got := tm.Route("app.example.com", "/admin/users", http.Header{})
	if got == nil || got.Namespace != "ns-owner" || got.Name != "legit" {
		t.Fatalf("Route(app.example.com, /admin/users) = %v, want ns-owner/legit", got)
	}

	if MatchAnyHost("app.example.com", []string{"app.example.com/admin"}) {
		t.Error("MatchAnyHost unexpectedly matched malformed host containing '/'")
	}
	if MatchAnyHost("app.example.com/admin", []string{"*"}) {
		t.Error("MatchAnyHost unexpectedly matched request host containing '/'")
	}
}

func TestPartiallyShadowedRouteRetainsValidTraffic(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	older := testIR("default", "route-a", t0, hostRule("/api", "app.example.com"))
	newer := testIR("default", "route-b", t1, httpv1beta1.RoutingRule{
		Hosts: []string{"app.example.com"},
		Paths: []httpv1beta1.PathMatch{{Value: "/api"}, {Value: "/orders"}},
	})

	tm := NewTableMemory().Remember(&older).Remember(&newer)

	if got := tm.Route("app.example.com", "/api/items", http.Header{}); got == nil || got.Name != "route-a" {
		t.Fatalf("expected /api/items to route to route-a, got %v", got)
	}
	if got := tm.Route("app.example.com", "/orders/123", http.Header{}); got == nil || got.Name != "route-b" {
		t.Fatalf("expected /orders/123 to continue routing to partially shadowed route-b, got %v", got)
	}

	conflicts := DetectConflicts([]httpv1beta1.InterceptorRoute{newer, older})
	c, ok := conflicts["default/route-b"]
	if !ok {
		t.Fatal("expected default/route-b to be reported in DetectConflicts")
	}
	if c.FullyShadowed() {
		t.Errorf("expected default/route-b to be partially shadowed, got %+v", c)
	}
	if c.Shadowed != 1 || c.Total != 2 {
		t.Errorf("got Shadowed=%d Total=%d, want 1 and 2", c.Shadowed, c.Total)
	}
}

func maxExpandedRules() []httpv1beta1.RoutingRule {
	const (
		numRules = 16
		numHosts = 16
		numPaths = 64
	)

	hosts := make([]string, numHosts)
	for h := range numHosts {
		hosts[h] = fmt.Sprintf("host-%d.example.com", h)
	}
	paths := make([]httpv1beta1.PathMatch, numPaths)
	for p := range numPaths {
		paths[p] = httpv1beta1.PathMatch{Value: fmt.Sprintf("/p-%d", p)}
	}

	rules := make([]httpv1beta1.RoutingRule, numRules)
	for r := range numRules {
		val := fmt.Sprintf("v-%d", r)
		rules[r] = httpv1beta1.RoutingRule{
			Hosts:   hosts,
			Paths:   paths,
			Headers: []httpv1beta1.HeaderMatch{{Name: "X-Shard", Value: &val}},
		}
	}
	return rules
}

func TestDetectConflicts_MaxExpandedRulesPerformance(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rules := maxExpandedRules() // 16 * 16 * 64 = 16,384 unique signatures

	older := testIR("ns-a", "older", t0, rules...)
	newer := testIR("ns-b", "newer", t0.Add(time.Minute), rules...)

	start := time.Now()
	conflicts := DetectConflicts([]httpv1beta1.InterceptorRoute{newer, older})
	elapsed := time.Since(start)

	const wantTotal = 16 * 16 * 64
	c, ok := conflicts["ns-b/newer"]
	if !ok {
		t.Fatal("expected ns-b/newer to conflict")
	}
	if c.Shadowed != wantTotal || c.Total != wantTotal || !c.FullyShadowed() {
		t.Fatalf("got conflict %+v, want Shadowed=%d Total=%d FullyShadowed=true", c, wantTotal, wantTotal)
	}
	if elapsed > 2*time.Second {
		t.Errorf("DetectConflicts took %v for %d expanded signatures per route; expected linear-time completion", elapsed, wantTotal)
	}
}

func BenchmarkDetectConflicts_MaxExpandedRules(b *testing.B) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rules := maxExpandedRules()
	routes := []httpv1beta1.InterceptorRoute{
		testIR("ns-b", "newer", t0.Add(time.Minute), rules...),
		testIR("ns-a", "older", t0, rules...),
	}

	b.ResetTimer()
	for b.Loop() {
		_ = DetectConflicts(routes)
	}
}
