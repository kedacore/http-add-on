package http

import (
	"context"
	"errors"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	"github.com/kedacore/http-add-on/pkg/k8s"
	"github.com/kedacore/http-add-on/pkg/routing"
)

// InterceptorRouteReconciler reconciles InterceptorRoute objects.
type InterceptorRouteReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=http.keda.sh,resources=interceptorroutes,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=http.keda.sh,resources=interceptorroutes/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=http.keda.sh,resources=interceptorroutes/finalizers,verbs=update

func (r *InterceptorRouteReconciler) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// A change to one InterceptorRoute can shadow or unshadow rules of any
	// other, so the Ready condition of all routes is re-evaluated together.
	// Both the operator (KEDA_HTTP_OPERATOR_WATCH_NAMESPACE) and the
	// interceptor (KEDA_HTTP_WATCH_NAMESPACE) should watch the same namespace
	// scope so conflict status reflects the exact route population served by
	// the interceptor.
	var irList httpv1beta1.InterceptorRouteList
	if err := r.List(ctx, &irList); err != nil {
		logger.Error(err, "Failed to list InterceptorRoutes")
		return ctrl.Result{}, err
	}

	conflicts := routing.DetectConflicts(irList.Items)

	var errs []error
	for i := range irList.Items {
		ir := &irList.Items[i]
		if !meta.SetStatusCondition(&ir.Status.Conditions, readyCondition(ir, conflicts)) {
			continue
		}

		if err := r.Client.Status().Update(ctx, ir); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			logger.Error(err, "Failed to update status", "namespace", ir.Namespace, "name", ir.Name)
			errs = append(errs, err)
		}
	}

	return ctrl.Result{}, errors.Join(errs...)
}

func readyCondition(ir *httpv1beta1.InterceptorRoute, conflicts map[string]routing.RouteConflict) metav1.Condition {
	if badHost, invalid := routing.FirstInvalidHost(ir); invalid {
		return metav1.Condition{
			Type:               httpv1beta1.ConditionTypeReady,
			Status:             metav1.ConditionFalse,
			ObservedGeneration: ir.Generation,
			Reason:             httpv1beta1.ConditionReasonInvalidHost,
			Message:            fmt.Sprintf("Invalid host %q: host must not contain '/'", badHost),
		}
	}

	if conflict, ok := conflicts[k8s.ResourceKey(ir.Namespace, ir.Name)]; ok {
		status := metav1.ConditionFalse
		reason := httpv1beta1.ConditionReasonRouteConflict
		if !conflict.FullyShadowed() {
			status = metav1.ConditionTrue
			reason = httpv1beta1.ConditionReasonPartiallyShadowed
		}
		return metav1.Condition{
			Type:               httpv1beta1.ConditionTypeReady,
			Status:             status,
			ObservedGeneration: ir.Generation,
			Reason:             reason,
			Message:            conflict.Message(ir.Namespace),
		}
	}

	return metav1.Condition{
		Type:               httpv1beta1.ConditionTypeReady,
		Status:             metav1.ConditionTrue,
		ObservedGeneration: ir.Generation,
		Reason:             httpv1beta1.ConditionReasonReconciled,
		Message:            "InterceptorRoute reconciled",
	}
}

func coalesceReconcileRequests(context.Context, client.Object) []reconcile.Request {
	return []reconcile.Request{{}}
}

func (r *InterceptorRouteReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		Named("interceptorroute").
		Watches(
			&httpv1beta1.InterceptorRoute{},
			handler.EnqueueRequestsFromMapFunc(coalesceReconcileRequests),
			builder.WithPredicates(predicate.GenerationChangedPredicate{}),
		).
		Complete(r)
}
