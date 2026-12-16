package http

import (
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
)

func TestInterceptorRouteReconcile_NotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	reconciler := &InterceptorRouteReconciler{
		Client: client,
		Scheme: client.Scheme(),
	}

	result, err := reconciler.Reconcile(t.Context(), ctrl.Request{
		Namespace: "default",
		Name:      "does-not-exist",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result != (ctrl.Result{}) {
		t.Fatalf("expected empty result, got %v", result)
	}
}

func TestInterceptorRouteReconcile_SetsReadyCondition(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	ir := &httpv1beta1.InterceptorRoute{
		Namespace: "default",
		Name:      "test-route",
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{
				Service: "test-service",
				Port:    8080,
			},
		},
	}

	client := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(ir).
		WithStatusSubresource(ir).
		Build()

	reconciler := &InterceptorRouteReconciler{
		Client: client,
		Scheme: client.Scheme(),
	}

	nn := types.NamespacedName{
		Namespace: ir.Namespace,
		Name:      ir.Name,
	}
	_, err := reconciler.Reconcile(t.Context(), ctrl.Request{
		NamespacedName: nn,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var updated httpv1beta1.InterceptorRoute
	if err := client.Get(t.Context(), nn, &updated); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cond := meta.FindStatusCondition(updated.Status.Conditions, httpv1beta1.ConditionTypeReady)
	if cond == nil {
		t.Fatal("expected Ready condition was not found")
	}

	if cond.Status != metav1.ConditionTrue {
		t.Errorf("got Ready status %s, want %s", cond.Status, metav1.ConditionTrue)
	}
	if cond.Reason != httpv1beta1.ConditionReasonReconciled {
		t.Errorf("got Ready reason %q, want %q", cond.Reason, httpv1beta1.ConditionReasonReconciled)
	}
}

func newControllerTestSetup(objs ...client.Object) (client.Client, *InterceptorRouteReconciler) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	cl := fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithStatusSubresource(&httpv1beta1.InterceptorRoute{}).
		Build()

	return cl, &InterceptorRouteReconciler{
		Client: cl,
		Scheme: cl.Scheme(),
	}
}

func assertReadyCondition(t *testing.T, cl client.Client, ns, name string, wantStatus metav1.ConditionStatus, wantReason string) *metav1.Condition {
	t.Helper()

	var ir httpv1beta1.InterceptorRoute
	if err := cl.Get(t.Context(), types.NamespacedName{Namespace: ns, Name: name}, &ir); err != nil {
		t.Fatalf("failed to get %s/%s: %v", ns, name, err)
	}

	cond := meta.FindStatusCondition(ir.Status.Conditions, httpv1beta1.ConditionTypeReady)
	if cond == nil {
		t.Fatalf("%s/%s: expected Ready condition was not found", ns, name)
	}
	if cond.Status != wantStatus {
		t.Errorf("%s/%s: got Ready status %s, want %s (message: %q)", ns, name, cond.Status, wantStatus, cond.Message)
	}
	if cond.Reason != wantReason {
		t.Errorf("%s/%s: got Ready reason %q, want %q", ns, name, cond.Reason, wantReason)
	}
	if cond.ObservedGeneration != ir.Generation {
		t.Errorf("%s/%s: got ObservedGeneration %d, want %d", ns, name, cond.ObservedGeneration, ir.Generation)
	}
	return cond
}

func TestInterceptorRouteReconcile_DetectsConflictsAndSetsStatus(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	t.Run("same-namespace same target service marks newer route NotReady", func(t *testing.T) {
		winner := &httpv1beta1.InterceptorRoute{
			Namespace:         "default",
			Name:              "my-app",
			Generation:        1,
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
			Generation:        2,
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
				Rules: []httpv1beta1.RoutingRule{{
					Hosts: []string{"app.example.com"},
					Paths: []httpv1beta1.PathMatch{{Value: "/somethingelse"}},
				}},
			},
		}

		cl, reconciler := newControllerTestSetup(winner, conflicted)

		_, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "default", Name: "my-app-overwrite",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertReadyCondition(t, cl, "default", "my-app", metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)
		cond := assertReadyCondition(t, cl, "default", "my-app-overwrite", metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)
		if !strings.Contains(cond.Message, "default/my-app") {
			t.Errorf("expected conflict message %q to mention default/my-app", cond.Message)
		}
	})

	t.Run("cross-namespace overlapping host marks newer route NotReady", func(t *testing.T) {
		winner := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-a",
			Name:              "route-a",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t0),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "svc-a", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			},
		}
		conflicted := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-b",
			Name:              "route-b",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "svc-b", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"*.example.com"}}},
			},
		}

		cl, reconciler := newControllerTestSetup(winner, conflicted)

		_, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "ns-b", Name: "route-b",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		assertReadyCondition(t, cl, "ns-a", "route-a", metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)
		cond := assertReadyCondition(t, cl, "ns-b", "route-b", metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)
		if !strings.Contains(cond.Message, "ns-a/route-a") {
			t.Errorf("expected conflict message %q to mention ns-a/route-a", cond.Message)
		}
	})
}

func TestInterceptorRouteReconcile_PromotesPeerWhenWinnerDeletedOrUpdated(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Minute)

	t.Run("deleting winning route promotes conflicted peer on delete reconcile", func(t *testing.T) {
		winner := &httpv1beta1.InterceptorRoute{
			Namespace:         "default",
			Name:              "my-app",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t0),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			},
		}
		peer := &httpv1beta1.InterceptorRoute{
			Namespace:         "default",
			Name:              "my-app-overwrite",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "my-app-svc", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com"}}},
			},
		}

		cl, reconciler := newControllerTestSetup(winner, peer)

		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "default", Name: "my-app-overwrite",
		}); err != nil {
			t.Fatalf("initial reconcile failed: %v", err)
		}
		assertReadyCondition(t, cl, "default", "my-app-overwrite", metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)

		// Delete winner and trigger Reconcile ONLY for the deleted winner's NamespacedName.
		if err := cl.Delete(t.Context(), winner); err != nil {
			t.Fatalf("failed to delete winner: %v", err)
		}
		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "default", Name: "my-app",
		}); err != nil {
			t.Fatalf("delete reconcile failed: %v", err)
		}

		assertReadyCondition(t, cl, "default", "my-app-overwrite", metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)
	})

	t.Run("updating winning route to remove conflict promotes peer and skips unchanged updates", func(t *testing.T) {
		winner := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-a",
			Name:              "route-a",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t0),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "svc-a", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"shared.example.com"}}},
			},
		}
		peer := &httpv1beta1.InterceptorRoute{
			Namespace:         "ns-b",
			Name:              "route-b",
			Generation:        1,
			CreationTimestamp: metav1.NewTime(t1),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: "svc-b", Port: 8080},
				Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"shared.example.com"}}},
			},
		}

		cl, reconciler := newControllerTestSetup(winner, peer)

		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "ns-b", Name: "route-b",
		}); err != nil {
			t.Fatalf("initial reconcile failed: %v", err)
		}
		assertReadyCondition(t, cl, "ns-b", "route-b", metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)

		var latestWinner httpv1beta1.InterceptorRoute
		if err := cl.Get(t.Context(), types.NamespacedName{Namespace: "ns-a", Name: "route-a"}, &latestWinner); err != nil {
			t.Fatalf("failed to get winner: %v", err)
		}
		latestWinner.Generation = 2
		latestWinner.Spec.Rules = []httpv1beta1.RoutingRule{{Hosts: []string{"distinct.example.com"}}}
		if err := cl.Update(t.Context(), &latestWinner); err != nil {
			t.Fatalf("failed to update winner: %v", err)
		}

		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "ns-a", Name: "route-a",
		}); err != nil {
			t.Fatalf("update reconcile failed: %v", err)
		}

		assertReadyCondition(t, cl, "ns-a", "route-a", metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)
		assertReadyCondition(t, cl, "ns-b", "route-b", metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)

		// Capture resourceVersion and reconcile again to ensure unchanged statuses are not rewritten.
		var beforePeer httpv1beta1.InterceptorRoute
		if err := cl.Get(t.Context(), types.NamespacedName{Namespace: "ns-b", Name: "route-b"}, &beforePeer); err != nil {
			t.Fatalf("failed to get peer: %v", err)
		}
		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
			Namespace: "ns-a", Name: "route-a",
		}); err != nil {
			t.Fatalf("idempotent reconcile failed: %v", err)
		}
		var afterPeer httpv1beta1.InterceptorRoute
		if err := cl.Get(t.Context(), types.NamespacedName{Namespace: "ns-b", Name: "route-b"}, &afterPeer); err != nil {
			t.Fatalf("failed to get peer after second reconcile: %v", err)
		}
		if beforePeer.ResourceVersion != afterPeer.ResourceVersion {
			t.Errorf("expected unchanged ResourceVersion %q, got %q", beforePeer.ResourceVersion, afterPeer.ResourceVersion)
		}
	})
}

func TestInterceptorRouteReconcile_RejectsSlashInHost(t *testing.T) {
	ir := &httpv1beta1.InterceptorRoute{
		Namespace:  "default",
		Name:       "bad-host-route",
		Generation: 1,
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "my-svc", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com/admin"}}},
		},
	}

	cl, reconciler := newControllerTestSetup(ir)
	if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{
		Namespace: "default", Name: "bad-host-route",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	cond := assertReadyCondition(t, cl, "default", "bad-host-route", metav1.ConditionFalse, httpv1beta1.ConditionReasonInvalidHost)
	if !strings.Contains(cond.Message, "app.example.com/admin") {
		t.Errorf("expected message %q to mention invalid host", cond.Message)
	}
}
