package routing

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	"github.com/kedacore/http-add-on/pkg/k8s"
)

// RouteConflict describes routing rules of an InterceptorRoute that never
// receive traffic because a higher-precedence InterceptorRoute declares
// identical rules.
type RouteConflict struct {
	// WinnerNamespace and WinnerName identify the InterceptorRoute that
	// receives the traffic of the first shadowed rule.
	WinnerNamespace string
	WinnerName      string
	// Rule describes the first shadowed rule.
	Rule string
	// Shadowed is the number of unique normalized rules shadowed by
	// higher-precedence InterceptorRoutes.
	Shadowed int
	// Total is the total number of unique valid normalized rules on the
	// InterceptorRoute.
	Total int
}

// FullyShadowed reports whether every valid routing rule of the
// InterceptorRoute is shadowed.
func (c RouteConflict) FullyShadowed() bool {
	return c.Total > 0 && c.Shadowed >= c.Total
}

// Message returns a status message for the shadowed InterceptorRoute living in
// namespace. The winning route is only named when it lives in the same
// namespace, so status never discloses InterceptorRoutes of other namespaces.
func (c RouteConflict) Message(namespace string) string {
	winner := "an InterceptorRoute in another namespace"
	if c.WinnerNamespace == namespace {
		winner = fmt.Sprintf("InterceptorRoute %q", c.WinnerName)
	}
	msg := fmt.Sprintf("Routing rule for %s is shadowed by %s that takes precedence", c.Rule, winner)
	if !c.FullyShadowed() && c.Total > 0 {
		msg += fmt.Sprintf(" (%d of %d rules shadowed)", c.Shadowed, c.Total)
	} else if more := c.Shadowed - 1; more > 0 {
		msg += fmt.Sprintf(" (%d more rules shadowed)", more)
	}
	return msg
}

type ruleSignature struct {
	host    string
	path    string
	headers string
}

// FirstInvalidHost returns the first host entry containing '/' across
// spec.rules and spec.staticRoutes, if any.
//
// Although the CRD schema forbids '/' in hosts on new or updated resources,
// pre-existing stored resources created before a CRD upgrade can retain them.
func FirstInvalidHost(ir *httpv1beta1.InterceptorRoute) (string, bool) {
	if ir == nil {
		return "", false
	}
	for _, rule := range ir.Spec.Rules {
		for _, h := range rule.Hosts {
			if strings.Contains(h, "/") {
				return h, true
			}
		}
	}
	for _, sr := range ir.Spec.StaticRoutes {
		for _, rule := range sr.Rules {
			for _, h := range rule.Hosts {
				if strings.Contains(h, "/") {
					return h, true
				}
			}
		}
	}
	return "", false
}

// DetectConflicts returns the InterceptorRoutes, keyed by
// k8s.ResourceKey(namespace, name), that have at least one routing rule
// shadowed by an identical rule (same normalized host, path prefix and header
// matchers) of another InterceptorRoute that takes precedence in TableMemory.
//
// Overlapping rules with different specificity (exact vs wildcard host,
// different path prefixes or header matchers) are not conflicts, as the most
// specific rule wins per request. Malformed host entries containing '/' are
// skipped to match newKeysFromRoutingRule. Detection is informational only and
// does not change routing.
func DetectConflicts(items []httpv1beta1.InterceptorRoute) map[string]RouteConflict {
	routes := make([]*httpv1beta1.InterceptorRoute, len(items))
	for i := range items {
		routes[i] = &items[i]
	}
	slices.SortFunc(routes, compareRoutePrecedence)

	owners := make(map[ruleSignature]*httpv1beta1.InterceptorRoute)
	conflicts := make(map[string]RouteConflict)
	for _, ir := range routes {
		sigs := ruleSignatures(ir)
		conflict := RouteConflict{Total: len(sigs)}
		for _, sig := range sigs {
			owner, owned := owners[sig]
			if !owned {
				owners[sig] = ir
				continue
			}
			if conflict.Shadowed == 0 {
				conflict.WinnerNamespace = owner.Namespace
				conflict.WinnerName = owner.Name
				conflict.Rule = sig.String()
			}
			conflict.Shadowed++
		}
		if conflict.Shadowed > 0 {
			conflicts[k8s.ResourceKey(ir.Namespace, ir.Name)] = conflict
		}
	}
	return conflicts
}

// compareRoutePrecedence orders InterceptorRoutes whose rules have identical
// keys and header matchers: oldest first, then by namespace and name
// (descending). TableMemory uses it as its final tiebreaker.
func compareRoutePrecedence(a, b *httpv1beta1.InterceptorRoute) int {
	if diff := a.CreationTimestamp.Compare(b.CreationTimestamp.Time); diff != 0 {
		return diff
	}
	if diff := strings.Compare(b.Namespace, a.Namespace); diff != 0 {
		return diff
	}
	return strings.Compare(b.Name, a.Name)
}

// ruleSignatures returns the unique valid normalized rule signatures of ir, in spec order.
func ruleSignatures(ir *httpv1beta1.InterceptorRoute) []ruleSignature {
	var sigs []ruleSignature
	seen := make(map[ruleSignature]struct{})
	for _, rule := range ir.Spec.Rules {
		hosts := rule.Hosts
		if len(hosts) == 0 {
			hosts = []string{catchAllHostKey}
		}
		paths := rule.Paths
		if len(paths) == 0 {
			paths = []httpv1beta1.PathMatch{{}}
		}
		headers := headersSignature(rule.Headers)

		for _, h := range hosts {
			if strings.Contains(h, "/") {
				continue
			}
			host := normalizeHostname(h)
			if isCatchAllHostname(host) {
				host = catchAllHostKey
			}
			for _, p := range paths {
				sig := ruleSignature{host: host, path: normalizePath(p.Value), headers: headers}
				if _, exists := seen[sig]; !exists {
					seen[sig] = struct{}{}
					sigs = append(sigs, sig)
				}
			}
		}
	}
	return sigs
}

// headersSignature returns an order- and case-insensitive (for names)
// representation of header matchers.
func headersSignature(headers []httpv1beta1.HeaderMatch) string {
	if len(headers) == 0 {
		return ""
	}
	parts := make([]string, len(headers))
	for i, h := range headers {
		parts[i] = strconv.Quote(http.CanonicalHeaderKey(h.Name))
		if h.Value != nil {
			parts[i] += "=" + strconv.Quote(*h.Value)
		}
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	return strings.Join(parts, ",")
}

func (s ruleSignature) String() string {
	desc := fmt.Sprintf("host %q and path %q", s.host, "/"+s.path)
	if s.headers != "" {
		desc += " with identical header matchers"
	}
	return desc
}
