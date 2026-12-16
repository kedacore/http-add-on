package v1beta1

// Condition type for InterceptorRoute.
const (
	// ConditionTypeReady indicates whether the InterceptorRoute is ready.
	ConditionTypeReady = "Ready"
)

// Condition reasons for InterceptorRoute.
const (
	// ConditionReasonReconciled indicates reconciliation completed successfully.
	ConditionReasonReconciled = "Reconciled"
	// ConditionReasonRouteConflict indicates the InterceptorRoute conflicts with another route.
	ConditionReasonRouteConflict = "RouteConflict"
	// ConditionReasonInvalidHost indicates the InterceptorRoute specifies an invalid host pattern.
	ConditionReasonInvalidHost = "InvalidHost"
)
