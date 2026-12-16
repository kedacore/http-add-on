package routing

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	kedacache "github.com/kedacore/http-add-on/pkg/cache"
	"github.com/kedacore/http-add-on/pkg/queue"
)

func newTestClient(objs ...client.Object) client.Client {
	return fake.NewClientBuilder().
		WithScheme(kedacache.NewScheme()).
		WithObjects(objs...).
		Build()
}

func startTableAndWaitForSync(t *testing.T, tbl Table) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		_ = tbl.Start(ctx)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tbl.HasSynced() {
			return cancel
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	t.Fatal("table did not sync within timeout")
	return cancel
}

func TestTableRoute_NilRequest(t *testing.T) {
	cl := newTestClient()
	tbl := NewTable(cl, queue.NewMemory())

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	result := tbl.Route(nil)
	if result != nil {
		t.Error("expected nil for nil request")
	}
}

func TestTableRoute(t *testing.T) {
	first := &httpv1beta1.InterceptorRoute{
		Name: "first", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"first.example.com"}}},
		},
	}
	second := &httpv1beta1.InterceptorRoute{
		Name: "second", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"second.example.com"}}},
		},
	}

	tests := map[string][]*httpv1beta1.InterceptorRoute{
		"single host":    {first},
		"multiple hosts": {first, second},
	}

	for name, irs := range tests {
		t.Run(name, func(t *testing.T) {
			objs := make([]client.Object, len(irs))
			for i, ir := range irs {
				objs[i] = ir
			}

			cl := newTestClient(objs...)
			tbl := NewTable(cl, queue.NewMemory())

			cancel := startTableAndWaitForSync(t, tbl)
			defer cancel()

			for _, ir := range irs {
				host := ir.Spec.Rules[0].Hosts[0]
				req, _ := http.NewRequest("GET", "http://"+host+"/test", nil)
				if result := tbl.Route(req); result == nil || result.Name != ir.Name {
					t.Errorf("host %q: expected %q, got %v", host, ir.Name, result)
				}
			}

			unknownReq, _ := http.NewRequest("GET", "http://unknown.example.com/test", nil)
			if tbl.Route(unknownReq) != nil {
				t.Error("expected nil for unknown host")
			}
		})
	}
}

func TestTableRoute_CaseInsensitiveHost(t *testing.T) {
	exact := &httpv1beta1.InterceptorRoute{
		Name: "exact", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"Api.Example.com"}}},
		},
	}
	wildcard := &httpv1beta1.InterceptorRoute{
		Name: "wildcard", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"*.apps.example.com"}}},
		},
	}

	cl := newTestClient(exact, wildcard)
	tbl := NewTable(cl, queue.NewMemory())

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	tests := map[string]string{
		"api.example.com":          "exact",
		"API.EXAMPLE.COM:8080":     "exact",
		"Api.Example.com":          "exact",
		"foo.apps.example.com":     "wildcard",
		"Foo.Apps.Example.COM:443": "wildcard",
	}

	for host, want := range tests {
		t.Run(host, func(t *testing.T) {
			req, _ := http.NewRequest("GET", "http://example.invalid/test", nil)
			req.Host = host
			if result := tbl.Route(req); result == nil || result.Name != want {
				t.Errorf("host %q: expected %q, got %v", host, want, result)
			}
		})
	}
}

func TestTableHasSynced(t *testing.T) {
	cl := newTestClient()
	tbl := NewTable(cl, queue.NewMemory())

	// Initially not synced
	if tbl.HasSynced() {
		t.Error("expected HasSynced to be false initially")
	}

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	// Now synced
	if !tbl.HasSynced() {
		t.Error("expected HasSynced to be true after sync")
	}
}

func TestTableHealthCheck(t *testing.T) {
	cl := newTestClient()
	tbl := NewTable(cl, queue.NewMemory())

	ctx := context.Background()

	// Initially not synced, health check should fail
	err := tbl.HealthCheck(ctx)
	if err == nil {
		t.Error("expected error when not synced")
	}
	if !errors.Is(err, errNotSyncedTable) {
		t.Errorf("expected errNotSyncedTable, got: %v", err)
	}

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	// Now healthy
	err = tbl.HealthCheck(ctx)
	if err != nil {
		t.Errorf("expected no error when synced, got: %v", err)
	}
}

func TestTableSignal_TriggersRefresh(t *testing.T) {
	ir := &httpv1beta1.InterceptorRoute{
		Name: "initial", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"initial.example.com"}}},
		},
	}

	cl := newTestClient(ir)
	tbl := NewTable(cl, queue.NewMemory())

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	// Verify initial routing works
	req, _ := http.NewRequest("GET", "http://initial.example.com/test", nil)
	result := tbl.Route(req)
	if result == nil || result.Name != "initial" {
		t.Fatal("expected to route to 'initial'")
	}

	// Add a new object directly to the fake client
	newIR := &httpv1beta1.InterceptorRoute{
		Name: "new-object", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"new.example.com"}}},
		},
	}
	if err := cl.Create(context.Background(), newIR); err != nil {
		t.Fatalf("failed to create InterceptorRoute: %v", err)
	}

	// Signal to trigger refresh
	tbl.Signal()

	// Wait for the new object to be picked up
	deadline := time.Now().Add(5 * time.Second)
	var newResult *httpv1beta1.InterceptorRoute
	newReq, _ := http.NewRequest("GET", "http://new.example.com/test", nil)
	for time.Now().Before(deadline) {
		newResult = tbl.Route(newReq)
		if newResult != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if newResult == nil {
		t.Fatal("expected to route to new object after Signal")
	}
	if newResult.Name != "new-object" {
		t.Errorf("expected name 'new-object', got %q", newResult.Name)
	}
}

func TestTableRefreshMemory_CancelsOnContextDone(t *testing.T) {
	cl := newTestClient()
	tbl := NewTable(cl, queue.NewMemory())

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan error, 1)
	go func() {
		done <- tbl.Start(ctx)
	}()

	// Wait for initial sync
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tbl.HasSynced() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Cancel context
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refreshMemory did not exit after context cancellation")
	}
}

func TestTableQueueCounterIntegration(t *testing.T) {
	ir := &httpv1beta1.InterceptorRoute{
		Name: "test-ir", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"example.com"}}},
			ScalingMetric: httpv1beta1.ScalingMetricSpec{
				RequestRate: &httpv1beta1.RequestRateTargetSpec{
					Window:      metav1.Duration{Duration: 2 * time.Minute},
					Granularity: metav1.Duration{Duration: 2 * time.Second},
				},
			},
		},
	}

	cl := newTestClient(ir)
	counter := queue.NewMemory()
	tbl := NewTable(cl, counter)

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	key := "default/test-ir"
	counts, err := counter.Current()
	if err != nil {
		t.Fatalf("failed to get current counts: %v", err)
	}
	if _, exists := counts[key]; !exists {
		t.Errorf("expected queue counter to have key %q", key)
	}
}

func TestTableSignal_DeletedObjectBecomesUnroutable(t *testing.T) {
	ir := &httpv1beta1.InterceptorRoute{
		Name: "to-delete", Namespace: "default",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Rules: []httpv1beta1.RoutingRule{{Hosts: []string{"delete.example.com"}}},
		},
	}

	cl := newTestClient(ir)
	counter := queue.NewMemory()
	tbl := NewTable(cl, counter)

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	// Verify initial routing works
	req, _ := http.NewRequest("GET", "http://delete.example.com/test", nil)
	result := tbl.Route(req)
	if result == nil || result.Name != "to-delete" {
		t.Fatal("expected to route to 'to-delete'")
	}

	// Verify key exists in counter
	key := "default/to-delete"
	counts, err := counter.Current()
	if err != nil {
		t.Fatalf("failed to get current counts: %v", err)
	}
	if _, exists := counts[key]; !exists {
		t.Fatalf("expected queue counter to have key %q before deletion", key)
	}

	// Delete the object
	if err := cl.Delete(context.Background(), ir); err != nil {
		t.Fatalf("failed to delete InterceptorRoute: %v", err)
	}

	// Signal to trigger refresh
	tbl.Signal()

	// Wait for the deletion to be picked up
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if tbl.Route(req) == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Verify object is no longer routable
	if tbl.Route(req) != nil {
		t.Error("expected deleted object to be unroutable")
	}

	// Verify key was removed from counter
	counts, err = counter.Current()
	if err != nil {
		t.Fatalf("failed to get current counts: %v", err)
	}
	if _, exists := counts[key]; exists {
		t.Errorf("expected queue counter to NOT have key %q after deletion", key)
	}
}

func TestTableRoute_ExcludesConflictedRoutes(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	t.Run("same-namespace same target service cannot expose extra path", func(t *testing.T) {
		winner := &httpv1beta1.InterceptorRoute{
			Namespace:         "default",
			Name:              "my-app",
			CreationTimestamp: metav1.NewTime(t0),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
				Rules: []httpv1beta1.RoutingRule{{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
				}},
			},
		}
		conflicted := &httpv1beta1.InterceptorRoute{
			Namespace:         "default",
			Name:              "my-app-overwrite",
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
				Rules: []httpv1beta1.RoutingRule{{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/somethingelse"}},
				}},
			},
		}

		cl := newTestClient(winner, conflicted)
		counter := queue.NewMemory()
		tbl := NewTable(cl, counter)

		cancel := startTableAndWaitForSync(t, tbl)
		defer cancel()

		apiReq, _ := http.NewRequest(http.MethodGet, "http://app.example.com/api", nil)
		if got := tbl.Route(apiReq); got == nil || got.Name != "my-app" {
			t.Fatalf("expected /api to route to my-app, got %v", got)
		}

		otherReq, _ := http.NewRequest(http.MethodGet, "http://app.example.com/somethingelse", nil)
		if got := tbl.Route(otherReq); got != nil {
			t.Fatalf("expected /somethingelse from conflicted route to be unroutable, got %s/%s", got.Namespace, got.Name)
		}

		counts, err := counter.Current()
		if err != nil {
			t.Fatalf("failed to get current counts: %v", err)
		}
		if _, exists := counts["default/my-app"]; !exists {
			t.Error("expected queue counter to track accepted route default/my-app")
		}
		if _, exists := counts["default/my-app-overwrite"]; exists {
			t.Error("expected queue counter to exclude conflicted route default/my-app-overwrite")
		}
	})

	t.Run("cross-namespace newer route with longer path and header cannot hijack traffic", func(t *testing.T) {
		legit := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-a",
			Name:              "legit",
			CreationTimestamp: metav1.NewTime(t0),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "legit-svc", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			},
		}
		hijack := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-b",
			Name:              "hijack",
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "hijack-svc", Port: 8080},
				Rules: []httpv1beta1.RoutingRule{{
					Hosts:   []string{"app.example.com"},
					Paths:   []httpv1beta1.PathMatch{{Value: "/admin"}},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Hijack", Value: new("1")}},
				}},
			},
		}

		cl := newTestClient(legit, hijack)
		counter := queue.NewMemory()
		tbl := NewTable(cl, counter)

		cancel := startTableAndWaitForSync(t, tbl)
		defer cancel()

		req, _ := http.NewRequest(http.MethodGet, "http://app.example.com/admin", nil)
		req.Header.Set("X-Hijack", "1")
		got := tbl.Route(req)
		if got == nil || got.Namespace != "ns-a" || got.Name != "legit" {
			t.Fatalf("expected request to still route to ns-a/legit, got %v", got)
		}

		counts, err := counter.Current()
		if err != nil {
			t.Fatalf("failed to get current counts: %v", err)
		}
		if _, exists := counts["ns-b/hijack"]; exists {
			t.Error("expected queue counter to exclude conflicted route ns-b/hijack")
		}
	})
}

func TestTableSignal_DeletingWinnerPromotesConflictedRoute(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	winner := &httpv1beta1.InterceptorRoute{
		Namespace:         "default",
		Name:              "my-app",
		CreationTimestamp: metav1.NewTime(t0),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
			Rules: []httpv1beta1.RoutingRule{{
				Hosts: []string{"app.example.com"},
				Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
			}},
		},
	}
	standby := &httpv1beta1.InterceptorRoute{
		Namespace:         "default",
		Name:              "my-app-overwrite",
		CreationTimestamp: metav1.NewTime(t1),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
			Rules: []httpv1beta1.RoutingRule{{
				Hosts: []string{"app.example.com"},
				Paths: []httpv1beta1.PathMatch{{Value: "/somethingelse"}},
			}},
		},
	}

	cl := newTestClient(winner, standby)
	counter := queue.NewMemory()
	tbl := NewTable(cl, counter)

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	standbyReq, _ := http.NewRequest(http.MethodGet, "http://app.example.com/somethingelse", nil)
	if got := tbl.Route(standbyReq); got != nil {
		t.Fatalf("expected conflicted route to be unroutable before winner deletion, got %v", got)
	}

	if err := cl.Delete(t.Context(), winner); err != nil {
		t.Fatalf("failed to delete winner: %v", err)
	}
	tbl.Signal()

	deadline := time.Now().Add(5 * time.Second)
	var promoted *httpv1beta1.InterceptorRoute
	for time.Now().Before(deadline) {
		promoted = tbl.Route(standbyReq)
		if promoted != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if promoted == nil || promoted.Name != "my-app-overwrite" {
		t.Fatalf("expected my-app-overwrite to be promoted after winner deletion, got %v", promoted)
	}

	counts, err := counter.Current()
	if err != nil {
		t.Fatalf("failed to get current counts: %v", err)
	}
	if _, exists := counts["default/my-app"]; exists {
		t.Error("expected deleted winner default/my-app to be removed from queue counter")
	}
	if _, exists := counts["default/my-app-overwrite"]; !exists {
		t.Error("expected promoted route default/my-app-overwrite to be added to queue counter")
	}
}

func TestTableRoute_RejectsCrossNamespaceHostSlashAlias(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	legit := &httpv1beta1.InterceptorRoute{
		Namespace:         "ns-a",
		Name:              "legit",
		CreationTimestamp: metav1.NewTime(t0),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "legit-svc", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
		},
	}
	injected := &httpv1beta1.InterceptorRoute{
		Namespace:         "ns-b",
		Name:              "injected",
		CreationTimestamp: metav1.NewTime(t1),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "injected-svc", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com/admin"}}},
		},
	}

	cl := newTestClient(legit, injected)
	tbl := NewTable(cl, queue.NewMemory())

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	req, _ := http.NewRequest(http.MethodGet, "http://app.example.com/admin/secret", nil)
	got := tbl.Route(req)
	if got == nil || got.Namespace != "ns-a" || got.Name != "legit" {
		t.Fatalf("expected request to route to ns-a/legit, got %v", got)
	}
}

func TestTableSignal_PreservesInFlightConcurrencyAcrossDemotionAndPromotion(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	older := &httpv1beta1.InterceptorRoute{
		Namespace:         "ns-a",
		Name:              "older",
		CreationTimestamp: metav1.NewTime(t0),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "svc-older", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"older.example.com"}}},
		},
	}
	newer := &httpv1beta1.InterceptorRoute{
		Namespace:         "ns-b",
		Name:              "newer",
		CreationTimestamp: metav1.NewTime(t1),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "svc-newer", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"newer.example.com"}}},
		},
	}

	cl := newTestClient(older, newer)
	counter := queue.NewMemory()
	tbl := NewTable(cl, counter)

	cancel := startTableAndWaitForSync(t, tbl)
	defer cancel()

	newerKey := "ns-b/newer"
	// Simulate an admitted slow in-flight request on newer.
	if err := counter.Increase(newerKey, 1); err != nil {
		t.Fatalf("Increase failed: %v", err)
	}

	// Edit older to temporarily conflict with newer's hostname.
	var latestOlder httpv1beta1.InterceptorRoute
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(older), &latestOlder); err != nil {
		t.Fatalf("Get older failed: %v", err)
	}
	latestOlder.Spec.Rules = []httpv1beta1.RoutingRule{{Hosts: []string{"newer.example.com"}}}
	if err := cl.Update(t.Context(), &latestOlder); err != nil {
		t.Fatalf("Update older failed: %v", err)
	}
	tbl.Signal()

	newerReq, _ := http.NewRequest(http.MethodGet, "http://newer.example.com/", nil)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r := tbl.Route(newerReq); r != nil && r.Namespace == "ns-a" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// While conflicted, newer must be hidden from exported counts.
	countsWhileConflicted, err := counter.Current()
	if err != nil {
		t.Fatalf("Current failed: %v", err)
	}
	if _, visible := countsWhileConflicted[newerKey]; visible {
		t.Fatalf("expected conflicted route %q to be hidden from Current()", newerKey)
	}

	// Revert older so newer is promoted back while the first request is still in flight.
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(older), &latestOlder); err != nil {
		t.Fatalf("Get older failed: %v", err)
	}
	latestOlder.Spec.Rules = []httpv1beta1.RoutingRule{{Hosts: []string{"older.example.com"}}}
	if err := cl.Update(t.Context(), &latestOlder); err != nil {
		t.Fatalf("Update older failed: %v", err)
	}
	tbl.Signal()

	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r := tbl.Route(newerReq); r != nil && r.Namespace == "ns-b" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Admit a second request on newer, then complete the first slow request.
	if err := counter.Increase(newerKey, 1); err != nil {
		t.Fatalf("second Increase failed: %v", err)
	}
	if err := counter.Decrease(newerKey, 1); err != nil {
		t.Fatalf("Decrease failed: %v", err)
	}

	countsAfterPromotion, err := counter.Current()
	if err != nil {
		t.Fatalf("Current after promotion failed: %v", err)
	}
	got, visible := countsAfterPromotion[newerKey]
	if !visible {
		t.Fatalf("expected promoted route %q to be visible in Current()", newerKey)
	}
	if got.Concurrency != 1 {
		t.Errorf("Concurrency = %d, want 1 (in-flight request preserved across demotion/promotion)", got.Concurrency)
	}
}
