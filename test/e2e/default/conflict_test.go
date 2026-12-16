//go:build e2e

package default_test

import (
	"context"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/e2e-framework/klient/wait"
	"sigs.k8s.io/e2e-framework/klient/wait/conditions"
	"sigs.k8s.io/e2e-framework/pkg/envconf"
	"sigs.k8s.io/e2e-framework/pkg/features"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	h "github.com/kedacore/http-add-on/test/helpers"
)

func TestSameNamespaceRouteConflict(t *testing.T) {
	t.Parallel()

	var (
		irWinner   *httpv1beta1.InterceptorRoute
		irConflict *httpv1beta1.InterceptorRoute
	)

	feat := features.New("same-namespace-route-conflict").
		WithLabel("area", "routing").
		Setup(func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			f := h.NewFramework(ctx, t)

			app := f.CreateTestApp("my-app-svc", h.AppWithReplicas(1))
			f.WaitForReplicas(app, 1)

			irWinner = f.CreateInterceptorRoute("my-app", app,
				h.IRWithRules(httpv1beta1.RoutingRule{
					Hosts: []string{f.Hostname()},
					Paths: []httpv1beta1.PathMatch{{Value: "/v1"}},
				}),
			)

			irConflict = f.CreateInterceptorRouteNoWait("my-app-overwrite", app,
				h.IRWithRules(httpv1beta1.RoutingRule{
					Hosts: []string{f.Hostname()},
					Paths: []httpv1beta1.PathMatch{{Value: "/v2"}},
				}),
			)

			return ctx
		}).
		Assess("conflicted route is marked NotReady and excluded from routing", func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			f := h.NewFramework(ctx, t)

			cond := f.WaitForInterceptorRouteCondition(irConflict, metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)
			wantRef := f.Namespace() + "/my-app"
			if !strings.Contains(cond.Message, wantRef) {
				t.Errorf("expected conflict message %q to reference %q", cond.Message, wantRef)
			}

			f.AssertRouteReachesApp(h.Request{Host: f.Hostname(), Path: "/v1"}, "my-app-svc")
			f.AssertRouteRejected(h.Request{Host: f.Hostname(), Path: "/v2"})
			return ctx
		}).
		Assess("deleting winning route promotes standby route", func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			f := h.NewFramework(ctx, t)

			f.DeleteResource(irWinner)
			if err := wait.For(
				conditions.New(cfg.Client().Resources()).ResourceDeleted(irWinner),
				wait.WithTimeout(2*time.Minute),
			); err != nil {
				t.Fatalf("winning InterceptorRoute was not deleted: %v", err)
			}

			f.WaitForInterceptorRouteCondition(irConflict, metav1.ConditionTrue, httpv1beta1.ConditionReasonReconciled)

			f.AssertRouteRejected(h.Request{Host: f.Hostname(), Path: "/v1"})
			f.AssertRouteReachesApp(h.Request{Host: f.Hostname(), Path: "/v2"}, "my-app-svc")
			return ctx
		}).
		Feature()

	testenv.Test(t, feat)
}

func TestCrossNamespaceHostConflict(t *testing.T) {
	t.Parallel()

	var (
		fOther   *h.Framework
		irHijack *httpv1beta1.InterceptorRoute
	)

	feat := features.New("cross-namespace-host-conflict").
		WithLabel("area", "routing").
		Setup(func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			f := h.NewFramework(ctx, t)

			legitApp := f.CreateTestApp("legit-app", h.AppWithReplicas(1))
			f.WaitForReplicas(legitApp, 1)

			f.CreateInterceptorRoute("legit-ir", legitApp,
				h.IRWithHosts(f.Hostname()),
			)

			fOther = f.CreateSecondaryNamespace("conflict-peer")
			hijackApp := fOther.CreateTestApp("hijack-app", h.AppWithReplicas(1))
			fOther.WaitForReplicas(hijackApp, 1)

			irHijack = fOther.CreateInterceptorRouteNoWait("hijack-ir", hijackApp,
				h.IRWithRules(httpv1beta1.RoutingRule{
					Hosts:   []string{f.Hostname()},
					Paths:   []httpv1beta1.PathMatch{{Value: "/hijack"}},
					Headers: []httpv1beta1.HeaderMatch{{Name: "X-Hijack", Value: new("1")}},
				}),
			)

			return ctx
		}).
		Assess("cross-namespace route claiming same host is NotReady and cannot hijack traffic", func(ctx context.Context, t *testing.T, cfg *envconf.Config) context.Context {
			f := h.NewFramework(ctx, t)

			cond := fOther.WaitForInterceptorRouteCondition(irHijack, metav1.ConditionFalse, httpv1beta1.ConditionReasonRouteConflict)
			wantRef := f.Namespace() + "/legit-ir"
			if !strings.Contains(cond.Message, wantRef) {
				t.Errorf("expected conflict message %q to reference %q", cond.Message, wantRef)
			}

			f.AssertRouteReachesApp(h.Request{
				Host:    f.Hostname(),
				Path:    "/hijack",
				Headers: map[string]string{"X-Hijack": "1"},
			}, "legit-app")
			return ctx
		}).
		Feature()

	testenv.Test(t, feat)
}
