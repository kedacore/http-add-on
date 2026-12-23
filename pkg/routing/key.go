package routing

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
)

// catchAllHostKey is the internal routing key for catch-all host matching.
const catchAllHostKey = "*"

type (
	Key  []byte
	Keys []Key
)

var _ fmt.Stringer = (*Key)(nil)

func (k Key) String() string {
	return string(k)
}

// NewKey creates a routing key from hostname (without port) and path.
func NewKey(hostname string, path string) Key {
	path = strings.Trim(path, "/")

	var b strings.Builder
	b.Grow(len(hostname) + 1 + len(path) + 1)
	b.WriteString(hostname)
	b.WriteByte('/')
	b.WriteString(path)
	if path != "" {
		b.WriteByte('/')
	}
	return []byte(b.String())
}

// NewKeyFromURL creates a routing key from a URL.
func NewKeyFromURL(url *url.URL) Key {
	if url == nil {
		return nil
	}

	return NewKey(url.Hostname(), url.Path)
}

// NewKeyFromRequest creates a routing key from an HTTP request.
func NewKeyFromRequest(req *http.Request) Key {
	if req == nil || req.URL == nil {
		return nil
	}

	return NewKey(RequestHost(req), req.URL.Path)
}

// newKeysFromRoutingRule creates routing keys from a RoutingRule.
// Nil hosts default to catch-all, nil paths default to root.
func newKeysFromRoutingRule(rule httpv1beta1.RoutingRule) Keys {
	hosts := rule.Hosts
	if len(hosts) == 0 {
		hosts = []string{catchAllHostKey}
	}

	paths := rule.Paths
	if len(paths) == 0 {
		paths = []httpv1beta1.PathMatch{{}}
	}

	keys := make([]Key, 0, len(hosts)*len(paths))

	for _, hostname := range hosts {
		if strings.Contains(hostname, "/") {
			continue
		}
		hostname = normalizeHostname(hostname)
		if isCatchAllHostname(hostname) {
			hostname = catchAllHostKey
		}

		for _, path := range paths {
			key := NewKey(hostname, path.Value)
			keys = append(keys, key)
		}
	}

	return keys
}

// maxHostnameLength is the maximum length of a DNS name in text form (RFC 1035),
// excluding the optional trailing dot of a fully qualified name.
const maxHostnameLength = 253

// wildcardHostnames returns all wildcard patterns for a hostname,
// ordered from most specific to least specific.
// "foo.example.com" -> ["*.example.com", "*.com"]
// "localhost"       -> []  (single-label, no wildcards)
// ""                -> []  (empty, no wildcards)
// Hostnames longer than maxHostnameLength are not valid DNS names and get no
// wildcards; this also bounds the work done for oversized Host headers.
func wildcardHostnames(hostname string) []string {
	if hostname == "" || len(strings.TrimSuffix(hostname, ".")) > maxHostnameLength {
		return nil
	}

	// Count dots to pre-allocate exact capacity
	dotCount := strings.Count(hostname, ".")
	if dotCount == 0 {
		return nil // Single-label hostname
	}

	wildcards := make([]string, 0, dotCount)
	remaining := hostname

	for {
		// Use Index instead of SplitN to avoid []string allocation
		idx := strings.Index(remaining, ".")
		if idx == -1 {
			break
		}
		remaining = remaining[idx+1:]
		wildcards = append(wildcards, "*."+remaining)
	}

	return wildcards
}

// isCatchAllHostname returns true if hostname is a catch-all wildcard.
func isCatchAllHostname(hostname string) bool {
	return hostname == "*" || hostname == ""
}
