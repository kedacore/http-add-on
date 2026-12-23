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
	// ConditionReasonPartiallyShadowed indicates some routing rules of the
	// InterceptorRoute are shadowed by identical rules of another InterceptorRoute,
	// while at least one routing rule remains active.
	ConditionReasonPartiallyShadowed = "PartiallyShadowed"
	// ConditionReasonRouteConflict indicates all routing rules of the
	// InterceptorRoute are shadowed by identical rules of higher-precedence
	// InterceptorRoutes.
	ConditionReasonRouteConflict = "RouteConflict"
	// ConditionReasonInvalidHost indicates the InterceptorRoute contains a
	// malformed host entry (for example containing '/').
	ConditionReasonInvalidHost = "InvalidHost"
)
