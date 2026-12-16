package routing

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	"github.com/kedacore/http-add-on/pkg/k8s"
)

// RouteConflict describes why an InterceptorRoute was rejected due to a
// conflict with a higher-precedence InterceptorRoute.
type RouteConflict struct {
	WinnerNamespace string
	WinnerName      string
	Reason          string
}

// Message returns a human-readable status message describing the conflict.
func (c RouteConflict) Message() string {
	return fmt.Sprintf("Conflicts with InterceptorRoute %s/%s: %s", c.WinnerNamespace, c.WinnerName, c.Reason)
}

// RouteResolution holds the result of evaluating a set of InterceptorRoutes for conflicts.
type RouteResolution struct {
	// Accepted contains the non-conflicting InterceptorRoutes in precedence order.
	Accepted []*httpv1beta1.InterceptorRoute
	// Conflicts maps k8s.ResourceKey(namespace, name) to its RouteConflict for rejected routes.
	Conflicts map[string]RouteConflict
	// InvalidHosts maps k8s.ResourceKey(namespace, name) to a validation message for routes with malformed hosts.
	InvalidHosts map[string]string
}

type ruleSignature struct {
	host    string
	path    string
	headers string
}

type compiledRoute struct {
	ir          *httpv1beta1.InterceptorRoute
	invalidHost string
	hosts       []string
	rules       []ruleSignature
	ruleSet     map[ruleSignature]struct{}
}

// ResolveRoutes evaluates all InterceptorRoutes in deterministic precedence order
// (oldest CreationTimestamp, then ascending Namespace, then ascending Name) and
// partitions them into accepted routes and rejected (invalid or conflicting) routes.
//
// Each candidate is checked only against already-accepted routes so that a rejected
// route never transitively blocks lower-precedence non-conflicting routes.
func ResolveRoutes(items []httpv1beta1.InterceptorRoute) RouteResolution {
	candidates := make([]compiledRoute, len(items))
	for i := range items {
		candidates[i] = compileRoute(&items[i])
	}

	slices.SortFunc(candidates, func(a, b compiledRoute) int {
		return compareRoutePrecedence(a.ir, b.ir)
	})

	accepted := make([]compiledRoute, 0, len(candidates))
	res := RouteResolution{
		Accepted:     make([]*httpv1beta1.InterceptorRoute, 0, len(candidates)),
		Conflicts:    make(map[string]RouteConflict),
		InvalidHosts: make(map[string]string),
	}

	for _, cand := range candidates {
		if cand.invalidHost != "" {
			res.InvalidHosts[k8s.ResourceKey(cand.ir.Namespace, cand.ir.Name)] = fmt.Sprintf(
				"Invalid host %q: host must not contain '/'",
				cand.invalidHost,
			)
			continue
		}
		if conflict, hasConflict := findConflict(cand, accepted); hasConflict {
			res.Conflicts[k8s.ResourceKey(cand.ir.Namespace, cand.ir.Name)] = conflict
			continue
		}
		accepted = append(accepted, cand)
		res.Accepted = append(res.Accepted, cand.ir)
	}

	return res
}

func compareRoutePrecedence(a, b *httpv1beta1.InterceptorRoute) int {
	if diff := a.CreationTimestamp.Compare(b.CreationTimestamp.Time); diff != 0 {
		return diff
	}
	if diff := cmp.Compare(a.Namespace, b.Namespace); diff != 0 {
		return diff
	}
	return cmp.Compare(a.Name, b.Name)
}

func firstInvalidHost(ir *httpv1beta1.InterceptorRoute) (string, bool) {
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

func compileRoute(ir *httpv1beta1.InterceptorRoute) compiledRoute {
	cr := compiledRoute{
		ir:      ir,
		ruleSet: make(map[ruleSignature]struct{}),
	}
	if badHost, invalid := firstInvalidHost(ir); invalid {
		cr.invalidHost = badHost
		return cr
	}
	if len(ir.Spec.Rules) == 0 {
		return cr
	}

	seenHosts := make(map[string]struct{})
	for _, rule := range ir.Spec.Rules {
		rawHosts := rule.Hosts
		if len(rawHosts) == 0 {
			rawHosts = []string{catchAllHostKey}
		}

		rawPaths := rule.Paths
		if len(rawPaths) == 0 {
			rawPaths = []httpv1beta1.PathMatch{{}}
		}

		hdrSig := canonicalHeaders(rule.Headers)

		for _, h := range rawHosts {
			normHost := normalizeHostPattern(h)
			if _, ok := seenHosts[normHost]; !ok {
				seenHosts[normHost] = struct{}{}
				cr.hosts = append(cr.hosts, normHost)
			}

			for _, p := range rawPaths {
				sig := ruleSignature{
					host:    normHost,
					path:    normalizePath(p.Value),
					headers: hdrSig,
				}
				if _, ok := cr.ruleSet[sig]; !ok {
					cr.ruleSet[sig] = struct{}{}
					cr.rules = append(cr.rules, sig)
				}
			}
		}
	}

	return cr
}

func findConflict(cand compiledRoute, accepted []compiledRoute) (RouteConflict, bool) {
	for _, winner := range accepted {
		var (
			reason   string
			conflict bool
		)
		if cand.ir.Namespace == winner.ir.Namespace {
			reason, conflict = checkSameNamespaceConflict(cand, winner)
		} else {
			reason, conflict = checkCrossNamespaceConflict(cand, winner)
		}
		if conflict {
			return RouteConflict{
				WinnerNamespace: winner.ir.Namespace,
				WinnerName:      winner.ir.Name,
				Reason:          reason,
			}, true
		}
	}
	return RouteConflict{}, false
}

func checkSameNamespaceConflict(cand, winner compiledRoute) (string, bool) {
	if cand.ir.Spec.Target.Service != "" && cand.ir.Spec.Target.Service == winner.ir.Spec.Target.Service {
		return fmt.Sprintf("targets the same Service %q in namespace %q", cand.ir.Spec.Target.Service, cand.ir.Namespace), true
	}

	for _, sig := range cand.rules {
		if _, exists := winner.ruleSet[sig]; exists {
			return formatDuplicateRuleReason(sig), true
		}
	}

	return "", false
}

func checkCrossNamespaceConflict(cand, winner compiledRoute) (string, bool) {
	for _, candHost := range cand.hosts {
		for _, winHost := range winner.hosts {
			if hostsOverlap(candHost, winHost) {
				return fmt.Sprintf("host %q overlaps with an existing route in namespace %q", candHost, winner.ir.Namespace), true
			}
		}
	}
	return "", false
}

// hostsOverlap reports whether two normalized host patterns can match at least
// one common request hostname.
func hostsOverlap(a, b string) bool {
	if a == catchAllHostKey || b == catchAllHostKey || a == b {
		return true
	}

	aWild := strings.HasPrefix(a, "*.")
	bWild := strings.HasPrefix(b, "*.")

	switch {
	case aWild && bWild:
		aSuffix := a[1:] // keeps leading "."
		bSuffix := b[1:]
		return strings.HasSuffix(aSuffix, bSuffix) || strings.HasSuffix(bSuffix, aSuffix)
	case aWild:
		return strings.HasSuffix(b, a[1:])
	case bWild:
		return strings.HasSuffix(a, b[1:])
	default:
		return false
	}
}

func normalizeHostPattern(host string) string {
	norm := normalizeHostname(host)
	if isCatchAllHostname(norm) {
		return catchAllHostKey
	}
	return norm
}

type canonicalHeader struct {
	name     string
	hasValue bool
	value    string
}

func canonicalHeaders(headers []httpv1beta1.HeaderMatch) string {
	if len(headers) == 0 {
		return ""
	}

	items := make([]canonicalHeader, len(headers))
	for i, m := range headers {
		item := canonicalHeader{
			name: http.CanonicalHeaderKey(m.Name),
		}
		if m.Value != nil {
			item.hasValue = true
			item.value = *m.Value
		}
		items[i] = item
	}

	slices.SortFunc(items, func(a, b canonicalHeader) int {
		if diff := cmp.Compare(a.name, b.name); diff != 0 {
			return diff
		}
		if a.hasValue != b.hasValue {
			if !a.hasValue {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.value, b.value)
	})
	items = slices.Compact(items)

	var b strings.Builder
	for _, item := range items {
		b.WriteString(strconv.Itoa(len(item.name)))
		b.WriteByte(':')
		b.WriteString(item.name)
		if item.hasValue {
			b.WriteByte('=')
			b.WriteString(strconv.Itoa(len(item.value)))
			b.WriteByte(':')
			b.WriteString(item.value)
		} else {
			b.WriteByte('*')
		}
		b.WriteByte(';')
	}
	return b.String()
}

func formatDuplicateRuleReason(sig ruleSignature) string {
	pathDisplay := "/" + sig.path
	if sig.headers != "" {
		return fmt.Sprintf("duplicate routing rule for host %q, path %q, and matching headers", sig.host, pathDisplay)
	}
	return fmt.Sprintf("duplicate routing rule for host %q and path %q", sig.host, pathDisplay)
}
