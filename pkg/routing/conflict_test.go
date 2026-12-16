package routing

import (
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	"github.com/kedacore/http-add-on/pkg/k8s"
)

func testIR(ns, name, service string, createdAt time.Time, rules ...httpv1beta1.RoutingRule) httpv1beta1.InterceptorRoute {
	return httpv1beta1.InterceptorRoute{
		Namespace:         ns,
		Name:              name,
		CreationTimestamp: metav1.NewTime(createdAt),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{
				Service: service,
				Port:    8080,
			},
			Rules: rules,
		},
	}
}

func acceptedKeys(res RouteResolution) []string {
	keys := make([]string, 0, len(res.Accepted))
	for _, ir := range res.Accepted {
		keys = append(keys, k8s.ResourceKey(ir.Namespace, ir.Name))
	}
	return keys
}

func TestResolveRoutes_CrossNamespaceHostConflicts(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	tests := []struct {
		name         string
		winnerRules  []httpv1beta1.RoutingRule
		candRules    []httpv1beta1.RoutingRule
		wantConflict bool
	}{
		{
			name:         "exact same host conflicts across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}, Paths: []httpv1beta1.PathMatch{{Value: "/v1"}}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}, Paths: []httpv1beta1.PathMatch{{Value: "/v2"}}}},
			wantConflict: true,
		},
		{
			name:         "case-insensitive and port-stripped host conflicts across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"App.Example.COM"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com:8443"}}},
			wantConflict: true,
		},
		{
			name:         "exact host conflicts with wildcard in another namespace",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"api.example.com"}}},
			wantConflict: true,
		},
		{
			name:         "wildcard conflicts with existing exact host in another namespace",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"sub.api.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			wantConflict: true,
		},
		{
			name:         "nested wildcard conflicts with parent wildcard across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"*.api.example.com"}}},
			wantConflict: true,
		},
		{
			name:         "explicit catch-all conflicts with specific host across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"*"}}},
			wantConflict: true,
		},
		{
			name:         "omitted hosts (implicit catch-all) conflicts across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Paths: []httpv1beta1.PathMatch{{Value: "/only-path"}}}},
			wantConflict: true,
		},
		{
			name:         "apex domain does not conflict with subdomain wildcard across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"example.com"}}},
			wantConflict: false,
		},
		{
			name:         "suffix-lookalike domain does not conflict with wildcard across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"*.badexample.com"}, Paths: []httpv1beta1.PathMatch{{Value: "/"}}}},
			wantConflict: false,
		},
		{
			name:         "sibling wildcards do not conflict across namespaces",
			winnerRules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.team-a.example.com"}}},
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"*.team-b.example.com"}}},
			wantConflict: false,
		},
		{
			name:         "empty rules slice does not claim catch-all host",
			winnerRules:  nil,
			candRules:    []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			wantConflict: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			winner := testIR("ns-a", "route-a", "svc-a", t0, tc.winnerRules...)
			cand := testIR("ns-b", "route-b", "svc-b", t1, tc.candRules...)

			// Pass candidate before winner in slice to verify input order does not affect precedence.
			res := ResolveRoutes([]httpv1beta1.InterceptorRoute{cand, winner})

			candKey := "ns-b/route-b"
			conflict, hasConflict := res.Conflicts[candKey]
			if hasConflict != tc.wantConflict {
				t.Fatalf("hasConflict = %v, want %v (conflicts: %+v)", hasConflict, tc.wantConflict, res.Conflicts)
			}

			if tc.wantConflict {
				if conflict.WinnerNamespace != "ns-a" || conflict.WinnerName != "route-a" {
					t.Errorf("winner = %s/%s, want ns-a/route-a", conflict.WinnerNamespace, conflict.WinnerName)
				}
				if !strings.Contains(conflict.Message(), "ns-a/route-a") {
					t.Errorf("expected conflict message %q to mention ns-a/route-a", conflict.Message())
				}
				if got := acceptedKeys(res); !slices.Equal(got, []string{"ns-a/route-a"}) {
					t.Errorf("accepted = %v, want [ns-a/route-a]", got)
				}
			} else {
				if got := acceptedKeys(res); !slices.Equal(got, []string{"ns-a/route-a", "ns-b/route-b"}) {
					t.Errorf("accepted = %v, want [ns-a/route-a ns-b/route-b]", got)
				}
			}
		})
	}
}

func TestResolveRoutes_SameNamespaceConflictsAndAllowedSharing(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	tests := []struct {
		name         string
		winner       httpv1beta1.InterceptorRoute
		cand         httpv1beta1.InterceptorRoute
		wantConflict bool
		wantReason   string
	}{
		{
			name: "same target service with different paths conflicts",
			winner: testIR("default", "my-app", "my-app-svc", t0,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
				},
			),
			cand: testIR("default", "my-app-overwrite", "my-app-svc", t1,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/somethingelse"}},
				},
			),
			wantConflict: true,
			wantReason:   `Service "my-app-svc"`,
		},
		{
			name: "duplicate host and normalized path without headers conflicts",
			winner: testIR("default", "route-a", "svc-a", t0,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
				},
			),
			cand: testIR("default", "route-b", "svc-b", t1,
				httpv1beta1.RoutingRule{
					Hosts: []string{"APP.EXAMPLE.COM"},
					Paths: []httpv1beta1.PathMatch{{Value: "/api/"}},
				},
			),
			wantConflict: true,
			wantReason:   "duplicate routing rule",
		},
		{
			name: "duplicate rule with canonically identical headers in different order conflicts",
			winner: testIR("default", "route-a", "svc-a", t0,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{
						{Name: "x-env", Value: new("prod")},
						{Name: "X-Debug"},
					},
				},
			),
			cand: testIR("default", "route-b", "svc-b", t1,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{
						{Name: "x-debug"},
						{Name: "X-Env", Value: new("prod")},
					},
				},
			),
			wantConflict: true,
			wantReason:   "duplicate routing rule",
		},
		{
			name: "same host with different paths targeting different services is allowed",
			winner: testIR("default", "route-a", "svc-a", t0,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/svc-a"}},
				},
			),
			cand: testIR("default", "route-b", "svc-b", t1,
				httpv1beta1.RoutingRule{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/svc-b"}},
				},
			),
			wantConflict: false,
		},
		{
			name: "same host and path with different header values targeting different services is allowed",
			winner: testIR("default", "ir-foo", "app-foo", t0,
				httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Route", Value: new("foo")}},
				},
			),
			cand: testIR("default", "ir-bar", "app-bar", t1,
				httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Route", Value: new("bar")}},
				},
			),
			wantConflict: false,
		},
		{
			name: "same host and path with exact header vs header presence targeting different services is allowed",
			winner: testIR("default", "ir-exact", "exact-app", t0,
				httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Debug", Value: new("verbose")}},
				},
			),
			cand: testIR("default", "ir-presence", "presence-app", t1,
				httpv1beta1.RoutingRule{
					Hosts:   []string{"app.example.com"},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Debug"}},
				},
			),
			wantConflict: false,
		},
		{
			name: "exact host and wildcard host in same namespace targeting different services is allowed",
			winner: testIR("default", "ir-exact", "specific-app", t0,
				httpv1beta1.RoutingRule{Hosts: []string{"specific.example.com"}},
			),
			cand: testIR("default", "ir-wildcard", "wildcard-app", t1,
				httpv1beta1.RoutingRule{Hosts: []string{"*.example.com"}},
			),
			wantConflict: false,
		},
		{
			name: "empty target service names do not falsely conflict on target equality",
			winner: testIR("default", "first", "", t0,
				httpv1beta1.RoutingRule{Hosts: []string{"first.example.com"}},
			),
			cand: testIR("default", "second", "", t1,
				httpv1beta1.RoutingRule{Hosts: []string{"second.example.com"}},
			),
			wantConflict: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := ResolveRoutes([]httpv1beta1.InterceptorRoute{tc.cand, tc.winner})

			candKey := k8s.ResourceKey(tc.cand.Namespace, tc.cand.Name)
			conflict, hasConflict := res.Conflicts[candKey]
			if hasConflict != tc.wantConflict {
				t.Fatalf("hasConflict = %v, want %v (conflicts: %+v)", hasConflict, tc.wantConflict, res.Conflicts)
			}

			if tc.wantConflict {
				if tc.wantReason != "" && !strings.Contains(conflict.Reason, tc.wantReason) {
					t.Errorf("conflict reason %q does not contain %q", conflict.Reason, tc.wantReason)
				}
			}
		})
	}
}

func TestResolveRoutes_PrecedenceTieBreakersAndNonTransitiveBlocking(t *testing.T) {
	sameTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	t.Run("tie-breaks equal creationTimestamp by ascending namespace then ascending name", func(t *testing.T) {
		myAppOverwrite := testIR("default", "my-app-overwrite", "my-app-svc", sameTime,
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com"}, Paths: []httpv1beta1.PathMatch{{Value: "/v2"}}},
		)
		myApp := testIR("default", "my-app", "my-app-svc", sameTime,
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com"}, Paths: []httpv1beta1.PathMatch{{Value: "/v1"}}},
		)

		res := ResolveRoutes([]httpv1beta1.InterceptorRoute{myAppOverwrite, myApp})
		if got := acceptedKeys(res); !slices.Equal(got, []string{"default/my-app"}) {
			t.Fatalf("accepted = %v, want [default/my-app]", got)
		}
		conflict, ok := res.Conflicts["default/my-app-overwrite"]
		if !ok {
			t.Fatal("expected default/my-app-overwrite to be marked conflicted")
		}
		if conflict.WinnerName != "my-app" {
			t.Errorf("winner = %q, want %q", conflict.WinnerName, "my-app")
		}

		// Cross-namespace equal timestamp tie-breaks by ascending namespace.
		nsB := testIR("ns-b", "alpha", "svc", sameTime, httpv1beta1.RoutingRule{Hosts: []string{"shared.example.com"}})
		nsA := testIR("ns-a", "zeta", "svc", sameTime, httpv1beta1.RoutingRule{Hosts: []string{"shared.example.com"}})

		crossRes := ResolveRoutes([]httpv1beta1.InterceptorRoute{nsB, nsA})
		if got := acceptedKeys(crossRes); !slices.Equal(got, []string{"ns-a/zeta"}) {
			t.Fatalf("accepted = %v, want [ns-a/zeta]", got)
		}
	})

	t.Run("rejected route does not transitively block lower-precedence non-conflicting routes", func(t *testing.T) {
		t0 := sameTime
		t1 := sameTime.Add(time.Minute)
		t2 := sameTime.Add(2 * time.Minute)

		// ir1 owns a.example.com in ns-1.
		ir1 := testIR("ns-1", "ir-1", "svc-1", t0,
			httpv1beta1.RoutingRule{Hosts: []string{"a.example.com"}},
		)
		// ir2 in ns-2 claims both a.example.com and b.example.com, so it loses to ir1.
		ir2 := testIR("ns-2", "ir-2", "svc-2", t1,
			httpv1beta1.RoutingRule{Hosts: []string{"a.example.com", "b.example.com"}},
		)
		// ir3 in ns-3 claims b.example.com; since ir2 was rejected, ir3 must be accepted.
		ir3 := testIR("ns-3", "ir-3", "svc-3", t2,
			httpv1beta1.RoutingRule{Hosts: []string{"b.example.com"}},
		)

		res := ResolveRoutes([]httpv1beta1.InterceptorRoute{ir3, ir2, ir1})
		if got := acceptedKeys(res); !slices.Equal(got, []string{"ns-1/ir-1", "ns-3/ir-3"}) {
			t.Fatalf("accepted = %v, want [ns-1/ir-1 ns-3/ir-3]", got)
		}
		if _, exists := res.Conflicts["ns-3/ir-3"]; exists {
			t.Errorf("ns-3/ir-3 should not be conflicted: %+v", res.Conflicts["ns-3/ir-3"])
		}
	})

	t.Run("single InterceptorRoute with overlapping internal rules never conflicts with itself", func(t *testing.T) {
		ir := testIR("default", "multi-rule", "shared-svc", sameTime,
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com", "*.example.com"}},
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com"}},
		)

		res := ResolveRoutes([]httpv1beta1.InterceptorRoute{ir})
		if len(res.Conflicts) != 0 {
			t.Fatalf("unexpected self-conflict: %+v", res.Conflicts)
		}
		if got := acceptedKeys(res); !slices.Equal(got, []string{"default/multi-rule"}) {
			t.Fatalf("accepted = %v, want [default/multi-rule]", got)
		}
	})

	t.Run("cross-namespace conflict message does not disclose winner private hostname pattern", func(t *testing.T) {
		winner := testIR("ns-a", "route-a", "svc-a", sameTime,
			httpv1beta1.RoutingRule{Hosts: []string{"secret-admin.internal.example.com"}},
		)
		prober := testIR("ns-b", "route-b", "svc-b", sameTime.Add(time.Minute),
			httpv1beta1.RoutingRule{Hosts: []string{"*.example.com"}},
		)

		res := ResolveRoutes([]httpv1beta1.InterceptorRoute{prober, winner})
		conflict, ok := res.Conflicts["ns-b/route-b"]
		if !ok {
			t.Fatal("expected ns-b/route-b to conflict")
		}
		if strings.Contains(conflict.Message(), "secret-admin.internal.example.com") {
			t.Errorf("conflict message %q leaked winner's private hostname pattern", conflict.Message())
		}
		if !strings.Contains(conflict.Message(), "ns-a/route-a") {
			t.Errorf("expected conflict message %q to identify winning route ns-a/route-a", conflict.Message())
		}
	})

	t.Run("rejects host values containing slash delimiter without blocking valid lower-precedence routes", func(t *testing.T) {
		malformed := testIR("ns-a", "malformed", "svc-a", sameTime,
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com/admin"}},
		)
		legit := testIR("ns-b", "legit", "svc-b", sameTime.Add(time.Minute),
			httpv1beta1.RoutingRule{Hosts: []string{"app.example.com"}},
		)

		res := ResolveRoutes([]httpv1beta1.InterceptorRoute{legit, malformed})
		if got := acceptedKeys(res); !slices.Equal(got, []string{"ns-b/legit"}) {
			t.Fatalf("accepted = %v, want [ns-b/legit]", got)
		}
		msg, invalid := res.InvalidHosts["ns-a/malformed"]
		if !invalid {
			t.Fatal("expected ns-a/malformed to be recorded in InvalidHosts")
		}
		if !strings.Contains(msg, "app.example.com/admin") {
			t.Errorf("expected InvalidHosts message %q to mention malformed host", msg)
		}
	})
}
