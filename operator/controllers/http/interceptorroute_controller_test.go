package http

import (
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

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

func TestInterceptorRouteReconcile_RouteConflicts(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	newIR := func(ns, name string, createdAt time.Time, rules ...httpv1beta1.RoutingRule) *httpv1beta1.InterceptorRoute {
		return &httpv1beta1.InterceptorRoute{
			Namespace:         ns,
			Name:              name,
			Generation:        1,
			CreationTimestamp: metav1.NewTime(createdAt),
			Spec: httpv1beta1.InterceptorRouteSpec{
				Target: httpv1beta1.TargetRef{Service: name, Port: 8080},
				Rules:  rules,
			},
		}
	}
	winner := newIR("team-a", "winner", t0, httpv1beta1.RoutingRule{
		Hosts: []string{"app.example.com"},
		Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
	})
	sameNSFull := newIR("team-a", "same-ns", t0.Add(time.Minute), httpv1beta1.RoutingRule{
		Hosts: []string{"app.example.com"},
		Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
	})
	otherNSFull := newIR("team-b", "other-ns", t0.Add(time.Minute), httpv1beta1.RoutingRule{
		Hosts: []string{"app.example.com"},
		Paths: []httpv1beta1.PathMatch{{Value: "/api"}},
	})
	partial := newIR("team-a", "partial", t0.Add(2*time.Minute), httpv1beta1.RoutingRule{
		Hosts: []string{"app.example.com"},
		Paths: []httpv1beta1.PathMatch{{Value: "/api"}, {Value: "/orders"}},
	})

	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(winner, sameNSFull, otherNSFull, partial).
		WithStatusSubresource(&httpv1beta1.InterceptorRoute{}).
		Build()
	reconciler := &InterceptorRouteReconciler{Client: cl, Scheme: cl.Scheme()}

	reconcileAndGetReady := func(t *testing.T, ir *httpv1beta1.InterceptorRoute) *metav1.Condition {
		t.Helper()
		if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got httpv1beta1.InterceptorRoute
		if err := cl.Get(t.Context(), client.ObjectKeyFromObject(ir), &got); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		cond := meta.FindStatusCondition(got.Status.Conditions, httpv1beta1.ConditionTypeReady)
		if cond == nil {
			t.Fatalf("%s/%s: Ready condition not found", ir.Namespace, ir.Name)
		}
		return cond
	}

	// A single coalesced reconcile updates the status of all routes.
	if cond := reconcileAndGetReady(t, winner); cond.Status != metav1.ConditionTrue || cond.Reason != httpv1beta1.ConditionReasonReconciled {
		t.Errorf("winner: got Ready %s/%s, want True/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonReconciled)
	}

	cond := reconcileAndGetReady(t, sameNSFull)
	if cond.Status != metav1.ConditionFalse || cond.Reason != httpv1beta1.ConditionReasonRouteConflict {
		t.Errorf("same-ns: got Ready %s/%s, want False/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonRouteConflict)
	}
	if !strings.Contains(cond.Message, `InterceptorRoute "winner"`) {
		t.Errorf("same-ns: message %q should name the winning route", cond.Message)
	}

	cond = reconcileAndGetReady(t, otherNSFull)
	if cond.Status != metav1.ConditionFalse || cond.Reason != httpv1beta1.ConditionReasonRouteConflict {
		t.Errorf("other-ns: got Ready %s/%s, want False/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonRouteConflict)
	}
	if strings.Contains(cond.Message, "team-a") || strings.Contains(cond.Message, "winner") {
		t.Errorf("other-ns: message %q must not disclose routes of other namespaces", cond.Message)
	}

	// Partially shadowed route remains Ready=True with Reason=PartiallyShadowed.
	cond = reconcileAndGetReady(t, partial)
	if cond.Status != metav1.ConditionTrue || cond.Reason != httpv1beta1.ConditionReasonPartiallyShadowed {
		t.Errorf("partial: got Ready %s/%s, want True/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonPartiallyShadowed)
	}
	if !strings.Contains(cond.Message, "(1 of 2 rules shadowed)") {
		t.Errorf("partial: message %q should report shadowed rule count", cond.Message)
	}

	// Deleting the winner promotes the next highest-precedence route (team-b > team-a).
	if err := cl.Delete(t.Context(), winner); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cond := reconcileAndGetReady(t, otherNSFull); cond.Status != metav1.ConditionTrue || cond.Reason != httpv1beta1.ConditionReasonReconciled {
		t.Errorf("other-ns after delete: got Ready %s/%s, want True/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonReconciled)
	}
	cond = reconcileAndGetReady(t, sameNSFull)
	if cond.Status != metav1.ConditionFalse || cond.Reason != httpv1beta1.ConditionReasonRouteConflict {
		t.Errorf("same-ns after delete: got Ready %s/%s, want False/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonRouteConflict)
	}
	cond = reconcileAndGetReady(t, partial)
	if cond.Status != metav1.ConditionTrue || cond.Reason != httpv1beta1.ConditionReasonPartiallyShadowed {
		t.Errorf("partial after delete: got Ready %s/%s, want True/%s", cond.Status, cond.Reason, httpv1beta1.ConditionReasonPartiallyShadowed)
	}
}

func TestInterceptorRouteReconcile_InvalidHostStatus(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	storedInvalid := &httpv1beta1.InterceptorRoute{
		Namespace:         "team-a",
		Name:              "stored-invalid",
		Generation:        1,
		CreationTimestamp: metav1.NewTime(t0),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "svc-a", Port: 8080},
			Rules:  []httpv1beta1.RoutingRule{{Hosts: []string{"app.example.com/admin"}}},
		},
	}
	validAdmin := &httpv1beta1.InterceptorRoute{
		Namespace:         "team-b",
		Name:              "valid-admin",
		Generation:        1,
		CreationTimestamp: metav1.NewTime(t0.Add(time.Minute)),
		Spec: httpv1beta1.InterceptorRouteSpec{
			Target: httpv1beta1.TargetRef{Service: "svc-b", Port: 8080},
			Rules: []httpv1beta1.RoutingRule{{
				Hosts: []string{"app.example.com"},
				Paths: []httpv1beta1.PathMatch{{Value: "/admin"}},
			}},
		},
	}

	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(storedInvalid, validAdmin).
		WithStatusSubresource(&httpv1beta1.InterceptorRoute{}).
		Build()
	reconciler := &InterceptorRouteReconciler{Client: cl, Scheme: cl.Scheme()}

	if _, err := reconciler.Reconcile(t.Context(), ctrl.Request{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var gotInvalid httpv1beta1.InterceptorRoute
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(storedInvalid), &gotInvalid); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cond := meta.FindStatusCondition(gotInvalid.Status.Conditions, httpv1beta1.ConditionTypeReady)
	if cond == nil || cond.Status != metav1.ConditionFalse || cond.Reason != httpv1beta1.ConditionReasonInvalidHost {
		t.Fatalf("stored-invalid: got Ready %+v, want False/%s", cond, httpv1beta1.ConditionReasonInvalidHost)
	}
	if !strings.Contains(cond.Message, "app.example.com/admin") {
		t.Errorf("stored-invalid: message %q should mention invalid host", cond.Message)
	}

	var gotValid httpv1beta1.InterceptorRoute
	if err := cl.Get(t.Context(), client.ObjectKeyFromObject(validAdmin), &gotValid); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	validCond := meta.FindStatusCondition(gotValid.Status.Conditions, httpv1beta1.ConditionTypeReady)
	if validCond == nil || validCond.Status != metav1.ConditionTrue || validCond.Reason != httpv1beta1.ConditionReasonReconciled {
		t.Fatalf("valid-admin: got Ready %+v, want True/%s", validCond, httpv1beta1.ConditionReasonReconciled)
	}
}

func TestCoalesceReconcileRequests(t *testing.T) {
	irA := &httpv1beta1.InterceptorRoute{Namespace: "ns-a", Name: "route-a"}
	irB := &httpv1beta1.InterceptorRoute{Namespace: "ns-b", Name: "route-b"}

	reqsA := coalesceReconcileRequests(t.Context(), irA)
	reqsB := coalesceReconcileRequests(t.Context(), irB)

	want := []reconcile.Request{{}}
	if !slices.Equal(reqsA, want) || !slices.Equal(reqsB, want) {
		t.Fatalf("coalesceReconcileRequests returned %v and %v, want both equal to %v", reqsA, reqsB, want)
	}
}

func TestInterceptorRouteReconciler_SetupWithManager(t *testing.T) {
	scheme := runtime.NewScheme()
	utilruntime.Must(httpv1beta1.AddToScheme(scheme))

	mgr, err := ctrl.NewManager(&rest.Config{Host: "https://127.0.0.1:6443"}, ctrl.Options{
		Scheme:  scheme,
		Metrics: server.Options{BindAddress: "0"},
	})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	reconciler := &InterceptorRouteReconciler{
		Client: mgr.GetClient(),
		Scheme: mgr.GetScheme(),
	}
	if err := reconciler.SetupWithManager(mgr); err != nil {
		t.Fatalf("SetupWithManager failed: %v", err)
	}
}
