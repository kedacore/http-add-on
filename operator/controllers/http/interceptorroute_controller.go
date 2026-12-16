package http

import (
	"context"
	"errors"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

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

	// List evaluates the operator's configured watch scope
	// (KEDA_HTTP_OPERATOR_WATCH_NAMESPACE), which must match the interceptor's
	// watch scope (KEDA_HTTP_WATCH_NAMESPACE) so Ready conditions reflect the
	// exact route population evaluated by the interceptor.
	var irList httpv1beta1.InterceptorRouteList
	if err := r.List(ctx, &irList); err != nil {
		logger.Error(err, "Failed to list InterceptorRoutes")
		return ctrl.Result{}, err
	}

	resolution := routing.ResolveRoutes(irList.Items)

	var errs []error
	for i := range irList.Items {
		ir := &irList.Items[i]
		desired := desiredReadyCondition(ir, resolution)
		if !needsConditionUpdate(ir.Status.Conditions, desired) {
			continue
		}

		meta.SetStatusCondition(&ir.Status.Conditions, desired)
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

func desiredReadyCondition(ir *httpv1beta1.InterceptorRoute, resolution routing.RouteResolution) metav1.Condition {
	key := k8s.ResourceKey(ir.Namespace, ir.Name)
	if invalidMsg, isInvalid := resolution.InvalidHosts[key]; isInvalid {
		return metav1.Condition{
			Type:               httpv1beta1.ConditionTypeReady,
			Status:             metav1.ConditionFalse,
			ObservedGeneration: ir.Generation,
			Reason:             httpv1beta1.ConditionReasonInvalidHost,
			Message:            invalidMsg,
		}
	}
	if conflict, hasConflict := resolution.Conflicts[key]; hasConflict {
		return metav1.Condition{
			Type:               httpv1beta1.ConditionTypeReady,
			Status:             metav1.ConditionFalse,
			ObservedGeneration: ir.Generation,
			Reason:             httpv1beta1.ConditionReasonRouteConflict,
			Message:            conflict.Message(),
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

func needsConditionUpdate(conditions []metav1.Condition, desired metav1.Condition) bool {
	existing := meta.FindStatusCondition(conditions, desired.Type)
	if existing == nil {
		return true
	}

	return existing.Status != desired.Status ||
		existing.Reason != desired.Reason ||
		existing.Message != desired.Message ||
		existing.ObservedGeneration != desired.ObservedGeneration
}

func (r *InterceptorRouteReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&httpv1beta1.InterceptorRoute{}, builder.WithPredicates(
			predicate.GenerationChangedPredicate{},
		)).
		Named("interceptorroute").
		Complete(r)
}
