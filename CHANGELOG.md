# Changelog

<!--
    New changelog entries must be inline with our changelog guidelines.
    Please refer to https://github.com/kedacore/keda/blob/main/CONTRIBUTING.md#Changelog to learn more.
-->

This changelog keeps track of work items that have been completed and are ready to be shipped in the next release.

## History

- [Unreleased](#unreleased)
- [v0.16.1](#v0161)
- [v0.16.0](#v0160)
- [v0.15.0](#v0150)
- [v0.14.0](#v0140)
- [v0.13.0](#v0130)
- [v0.12.2](#v0122)
- [v0.12.1](#v0121)
- [v0.12.0](#v0120)
- [v0.11.1](#v0111)
- [v0.11.0](#v0110)
- [v0.10.0](#v0100)
- [v0.9.0](#v090)
- [v0.8.0](#v080)
- [v0.7.0](#v070)
- [v0.6.0](#v060)
- [v0.5.0](#v050)

## Unreleased

### Breaking Changes

- **General**: Remove the deprecated HTTPScaledObject (v1alpha1) API; use InterceptorRoute instead. ([#1596](https://github.com/kedacore/http-add-on/issues/1596))
- **General**: TODO ([#TODO](https://github.com/kedacore/http-add-on/issues/TODO))

### New

### Improvements

- **General**: TODO ([#TODO](https://github.com/kedacore/http-add-on/issues/TODO))

### Fixes

- **General**: TODO ([#TODO](https://github.com/kedacore/http-add-on/issues/TODO))
- **Interceptor**: Allow `coldStart.maxPendingRequests: 0` to disable the pending-request limit for an individual route, overriding the global limit. ([#1801](https://github.com/kedacore/http-add-on/issues/1801))
- **Interceptor**: Apply the outbound TLS configuration to HTTPS backends reached through an `HTTPS_PROXY` ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Interceptor**: Forward the request query unchanged instead of dropping `;`-separated parameters ([#1816](https://github.com/kedacore/http-add-on/pull/1816))
- **Interceptor**: Log the escaped request path in access logs so encoded newlines cannot forge log lines ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Interceptor**: Match bracketed IPv6 hosts consistently in `InterceptorRoute` rules and requests, with or without a port ([#1835](https://github.com/kedacore/http-add-on/issues/1835))
- **Interceptor**: Match request hostnames case-insensitively when routing to an `InterceptorRoute` ([#1831](https://github.com/kedacore/http-add-on/issues/1831))
- **Interceptor**: Skip wildcard route lookups for hostnames longer than 253 bytes to prevent excessive memory use from oversized `Host` headers ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Operator**: Respect an explicit `--metrics-bind-address` when `--metrics-secure` is set instead of always binding to `:8443` ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Scaler**: Fall back to the default rate window and granularity for sub-second granularities and windows above 24h instead of crashing or exhausting memory ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Scaler**: Reject `GetMetrics` requests without a `scaledObjectRef` instead of crashing ([#1817](https://github.com/kedacore/http-add-on/issues/1817))

### Deprecations

- **General**: TODO ([#TODO](https://github.com/kedacore/http-add-on/issues/TODO))

### Other

- **General**: TODO ([#TODO](https://github.com/kedacore/http-add-on/issues/TODO))

## v0.16.1

### New

- **General**: Add NetworkPolicy examples for securing KEDA HTTP Add-on components ([#1602](https://github.com/kedacore/http-add-on/issues/1602))

### Improvements

- **General**: Validate InterceptorRoute sizes and durations: at most 16 rules, 16 hosts (253 characters each), 64 paths (1024 characters each) and 16 headers per rule, and at most 16 static routes with at most 16 rules each; timeouts must be valid non-negative durations, `requestRate.granularity` at least 1s and `requestRate.window` at most 24h. Existing objects are kept but must comply when the affected fields are changed ([#1817](https://github.com/kedacore/http-add-on/issues/1817))

### Fixes

- **Interceptor**: Allow `coldStart.maxPendingRequests: 0` to disable the pending-request limit for an individual route, overriding the global limit. ([#1801](https://github.com/kedacore/http-add-on/issues/1801))
- **Interceptor**: Apply the outbound TLS configuration to HTTPS backends reached through an `HTTPS_PROXY` ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Interceptor**: Fall back to a shorter matching path prefix when a longer prefix exists only for other headers, instead of returning `404` ([#1834](https://github.com/kedacore/http-add-on/pull/1834))
- **Interceptor**: Forward the request query unchanged instead of dropping `;`-separated parameters ([#1816](https://github.com/kedacore/http-add-on/pull/1816))
- **Interceptor**: Log the escaped request path in access logs so encoded newlines cannot forge log lines ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Interceptor**: Match request hostnames case-insensitively when routing to an `InterceptorRoute` ([#1831](https://github.com/kedacore/http-add-on/issues/1831))
- **Interceptor**: Skip wildcard route lookups for hostnames longer than 253 bytes to prevent excessive memory use from oversized `Host` headers ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Operator**: Respect an explicit `--metrics-bind-address` when `--metrics-secure` is set instead of always binding to `:8443` ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Scaler**: Fall back to the default rate window and granularity for sub-second granularities and windows above 24h instead of crashing or exhausting memory ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
- **Scaler**: Reject `GetMetrics` requests without a `scaledObjectRef` instead of crashing ([#1817](https://github.com/kedacore/http-add-on/issues/1817))
## v0.16.0

### New

- **General**: Add SLSA Build Level 2 provenance attestations for release and canary container images via `actions/attest`. Attestations are pushed to GHCR alongside images and can be verified with `gh attestation verify oci://ghcr.io/kedacore/http-add-on-operator:<version> --owner kedacore` ([#1604](https://github.com/kedacore/http-add-on/issues/1604))
- **General**: Add `staticRoutes` to InterceptorRoute for defining routes that should not trigger autoscaling, such as health checks, redirects, and maintenance pages. Supports `responseMode: WhenUnavailable` (forward to backend when ready, static response otherwise) and `responseMode: Always` (always serve static response) ([#1622](https://github.com/kedacore/http-add-on/issues/1622))
- **Interceptor**: Add `KEDA_HTTP_DIRECT_POD_ROUTING` environment variable (`true` | `false`, default `true`). When enabled, the interceptor routes requests directly to a ready pod IP instead of through the Service ClusterIP, bypassing kube-proxy and other Service-layer features (Service-level NetworkPolicy, session affinity, topology-aware routing). ([#1473](https://github.com/kedacore/http-add-on/issues/1473))
- **Interceptor**: Add `KEDA_HTTP_TLS_CA_DIRS` environment variable to trust custom CA bundles for outbound backend connections. ([#1728](https://github.com/kedacore/http-add-on/issues/1728))
- **Interceptor**: Bound cold-start pending requests with new InterceptorRoute fields `coldStart.maxPendingRequests` and `coldStart.overflow` (`Reject` | `Placeholder`), plus a global `KEDA_HTTP_COLD_START_MAX_PENDING_REQUESTS` env var (default `0`, unlimited). The limit applies per interceptor replica, so effective cluster-wide capacity scales with the replica count. Requests arriving when the limit is reached get `503` or the route's placeholder response, and are counted by the new `interceptor.cold_start.rejections` metric ([#1732](https://github.com/kedacore/http-add-on/issues/1732))

### Improvements

- **Interceptor**: Add `interceptor_cold_start_duration_seconds` histogram with `ready`, `timeout`, and `cancelled` outcomes to expose time spent waiting for scaled-from-zero backends to become ready ([#1721](https://github.com/kedacore/http-add-on/issues/1721))
- **Interceptor**: Extend `interceptor_request_duration_seconds` buckets up to `300s` (was `10s`) and add a `cold_start` label to both `interceptor_request_duration_seconds` and `interceptor_request_count_total`, identifying requests that waited for backend readiness, including waits that ended before the backend became ready ([#1776](https://github.com/kedacore/http-add-on/issues/1776))
- **Interceptor**: The forwarding transport sets TLS `ServerName` per-dial via `DialTLSContext`, using the original service hostname captured in context, so SNI stays correct when the upstream URL is rewritten to a pod IP. ([#1473](https://github.com/kedacore/http-add-on/issues/1473))
- **Interceptor**: TLS server name is captured in context by the routing middleware before any URL rewrites, so downstream transports always use the original service hostname for SNI. The routing middleware also resolves the upstream named port into context to drive direct-pod target selection. ([#1473](https://github.com/kedacore/http-add-on/issues/1473))
- **Interceptor**: Use certwatcher for the default serving certificate, enabling automatic reload on certificate rotation without restarts. ([#1715](https://github.com/kedacore/http-add-on/issues/1715))
- **Interceptor**: `ReadyEndpointsCache` now tracks full `(ip, port)` pairs per named port from EndpointSlices, enabling direct-pod routing (replaces the previous bool-only ready state). ([#1473](https://github.com/kedacore/http-add-on/issues/1473))

### Fixes

- **Interceptor**: Accept `TLS12`/`TLS13` TLS version format in addition to `1.2`/`1.3` for compatibility with KEDA and the operator ([#1718](https://github.com/kedacore/http-add-on/issues/1718))
- **Interceptor**: Report `499` instead of `502` when the client cancels the request before the backend responds, so cancelled requests are no longer counted as backend failures ([#1779](https://github.com/kedacore/http-add-on/issues/1779))
- **Scaler**: Bound each queue counts request to an interceptor pod by `KEDA_HTTP_QUEUE_TICK_DURATION` (minimum `250ms`), so one unresponsive interceptor can no longer stall metric collection ([#1730](https://github.com/kedacore/http-add-on/issues/1730))
- **Scaler**: Emit external-push activation events only on inactive-to-active transitions, preventing repeated active status updates from delaying scale-to-zero cooldown ([#1792](https://github.com/kedacore/http-add-on/issues/1792))
- **Scaler**: Fix scale-from-zero failing with 504 after long idle when using `requestRate` with large `window/granularity` ratios (>2000) ([#1692](https://github.com/kedacore/http-add-on/issues/1692))
- **Scaler**: Push changed scaling metric targets to KEDA through the `StreamMetricSpec` RPC, so editing the `scalingMetric` of an InterceptorRoute updates the HPA instead of requiring it to be deleted. Requires KEDA v2.21 or newer ([#1656](https://github.com/kedacore/http-add-on/issues/1656))

### Deprecations

- **Interceptor**: TLS policy env vars renamed from `KEDA_HTTP_PROXY_TLS_*` to `KEDA_HTTP_TLS_*` (`MIN_VERSION`, `MAX_VERSION`, `CIPHER_SUITES`, `CURVE_PREFERENCES`, `SKIP_VERIFY`). Old names still work but log a deprecation warning. ([#1718](https://github.com/kedacore/http-add-on/issues/1718))

## v0.15.0

### New

- **General**: Add s390x to supported release platforms ([#1662](https://github.com/kedacore/http-add-on/issues/1662))
- **General**: Add `coldStart.placeholder` support for returning static HTTP responses during scale-from-zero ([#874](https://github.com/kedacore/http-add-on/issues/874))
- **Interceptor**: Add HTTP/2 support (h2c and h2 over TLS), enabling autoscaling of gRPC workloads ([#1084](https://github.com/kedacore/http-add-on/issues/1084))
- **Interceptor**: Select backend transport based on Kubernetes `appProtocol` instead of mirroring the client's protocol. Cleartext backends default to HTTP/1.1 unless the Service port sets `appProtocol: kubernetes.io/h2c`; TLS backends negotiate via ALPN ([#1676](https://github.com/kedacore/http-add-on/issues/1676))
- **Scaler**: Add OpenTelemetry metrics and distributed tracing to the external scaler ([#965](https://github.com/kedacore/http-add-on/issues/965))

### Improvements

- **General**: Strip managed fields from controller-runtime cache to reduce memory consumption ([#1651](https://github.com/kedacore/http-add-on/issues/1651))

### Fixes

- **Interceptor**: Fix graceful shutdown so in-flight requests are drained before the process exits. The interceptor now waits for active handlers to complete (bounded by `KEDA_HTTP_DRAIN_TIMEOUT`), marks the readiness probe unhealthy immediately on SIGTERM, and delays listener closure by `KEDA_HTTP_SHUTDOWN_DELAY` to let Kubernetes propagate endpoint removal. ([#1636](https://github.com/kedacore/http-add-on/issues/1636))
- **Interceptor**: Fix panic with "invalid concurrent Body.Read call" when reverse proxy fails without consuming the request body ([#1668](https://github.com/kedacore/http-add-on/issues/1668))
- **Scaler**: Fix incorrect HPA values when both concurrency and requestRate metrics are configured ([#1659](https://github.com/kedacore/http-add-on/issues/1659))
- **Scaler**: Tolerate partial interceptor pod failures instead of restarting the scaler on a single unreachable endpoint; cache last-known concurrency for unreachable pods to prevent underreporting ([#1667](https://github.com/kedacore/http-add-on/issues/1667))

### Deprecations

- **Interceptor**: Remove `KEDA_HTTP_FORCE_HTTP2` environment variable. This is not a breaking change — HTTP/2 is now negotiated automatically. ([#1084](https://github.com/kedacore/http-add-on/issues/1084))
- **Operator**: Rename `KEDAHTTP_OPERATOR_EXTERNAL_SCALER_SERVICE` and `KEDAHTTP_OPERATOR_EXTERNAL_SCALER_PORT` environment variables to `KEDA_HTTP_OPERATOR_EXTERNAL_SCALER_SERVICE` and `KEDA_HTTP_OPERATOR_EXTERNAL_SCALER_PORT`. Old names are still accepted but log a deprecation warning and will be removed in a future release. ([#1623](https://github.com/kedacore/http-add-on/issues/1623))

## v0.14.0

### Breaking Changes

- **Interceptor**: Change default timeout behavior: request timeout (`KEDA_HTTP_REQUEST_TIMEOUT`) defaults to `0` (disabled), response header timeout (`KEDA_RESPONSE_HEADER_TIMEOUT` → `KEDA_HTTP_RESPONSE_HEADER_TIMEOUT`) defaults to `300s` (was `500ms`), and readiness timeout (`KEDA_CONDITION_WAIT_TIMEOUT` → `KEDA_HTTP_READINESS_TIMEOUT`) defaults to `0` (disabled, was `20s`). Timeout errors return 504 instead of 502. ([#1474](https://github.com/kedacore/http-add-on/issues/1474))
- **Interceptor**: Redesign interceptor metrics with bounded labels: `path`/`host` labels replaced by `route_name`/`route_namespace`; non-standard HTTP methods normalized to `_OTHER`; dashboards must be updated ([#1559](https://github.com/kedacore/http-add-on/issues/1559))
- **Interceptor**: Remove `KEDA_HTTP_TLS_HANDSHAKE_TIMEOUT`, `KEDA_HTTP_EXPECT_CONTINUE_TIMEOUT`, `KEDA_HTTP_KEEP_ALIVE`, `KEDA_HTTP_IDLE_CONN_TIMEOUT`, and `KEDA_HTTP_DIAL_RETRY_TIMEOUT` environment variables; these now use Go's `DefaultTransport` defaults. ([#1474](https://github.com/kedacore/http-add-on/issues/1474))
- **Interceptor**: Rename interceptor metrics to follow OTel semantic conventions: `interceptor_requests_total` → `interceptor_request_count_total`, `interceptor_pending_requests` → `interceptor_request_concurrency`, `interceptor_request_duration_seconds` unchanged ([#1589](https://github.com/kedacore/http-add-on/issues/1589))

### New

- **General**: Add `InterceptorRoute` CRD to separate routing/interceptor config from scaling config; `HTTPScaledObject` remains supported but will be deprecated in a future release ([#1501](https://github.com/kedacore/http-add-on/issues/1501))
- **Interceptor**: Add per-route timeout configuration via InterceptorRoute `timeouts` spec with `request`, `responseHeader`, and `readiness` fields. When unset, global env var defaults are used. When a fallback service is configured and no readiness timeout is set, it defaults to 30s. ([#1474](https://github.com/kedacore/http-add-on/issues/1474))
- **Operator**: Add `httpscaledobject.keda.sh/orphan-scaledobject` annotation to preserve ScaledObjects during HTTPScaledObject-to-InterceptorRoute migration ([#1593](https://github.com/kedacore/http-add-on/issues/1593))

### Improvements

- **Interceptor**: Support `OTEL_TRACES_SAMPLER` and `OTEL_TRACES_SAMPLER_ARG` for trace sampling configuration ([#1534](https://github.com/kedacore/http-add-on/issues/1534))
- **Scaler**: Move request-rate calculation from interceptor to scaler for a consistent view of request rate across all interceptor replicas ([#1557](https://github.com/kedacore/http-add-on/issues/1557))

### Fixes

- **Interceptor**: Restrict metrics endpoint to `/metrics` path only, matching the Prometheus scrape convention ([#1591](https://github.com/kedacore/http-add-on/issues/1591))

### Deprecations

- **Interceptor**: Deprecate `KEDA_CONDITION_WAIT_TIMEOUT` and `KEDA_RESPONSE_HEADER_TIMEOUT` environment variables in favor of `KEDA_HTTP_READINESS_TIMEOUT` and `KEDA_HTTP_RESPONSE_HEADER_TIMEOUT`. Old vars take precedence when set and log deprecation warnings. ([#1474](https://github.com/kedacore/http-add-on/issues/1474))
- **Operator**: Log deprecation warning for HTTPScaledObject resources, guiding users to migrate to InterceptorRoute ([#1595](https://github.com/kedacore/http-add-on/issues/1595))

### Other

- **General**: Remove legacy in-repo documentation in favor of [keda.sh/http-add-on](https://keda.sh/http-add-on/latest/) ([#1516](https://github.com/kedacore/http-add-on/issues/1516))

## v0.13.0

### Breaking Changes

- **Interceptor**: Remove B3 (Zipkin) trace propagation, only W3C TraceContext and W3C Baggage are now supported ([#1519](https://github.com/kedacore/http-add-on/issues/1519))

### Improvements

- **Docs**: Update design doc to use `scalingMetric`/`targetValue` instead of deprecated `targetPendingRequests` ([#1536](https://github.com/kedacore/http-add-on/pull/1536))
- **Interceptor**: Add env-based TLS configuration for min/max version, cipher suites, and curve preferences ([#1530](https://github.com/kedacore/http-add-on/pull/1530))
- **Interceptor**: Reduce interceptor latency and memory usage under high concurrency ([#1482](https://github.com/kedacore/http-add-on/pull/1482))
- **Interceptor**: Speed up endpoint readiness checks with a fast lookup cache ([#1472](https://github.com/kedacore/http-add-on/pull/1472))

### Fixes

- **General**: Fix `roundToNDigits` using `math.Round` instead of `math.Floor` to correctly round small negative floating-point errors to zero ([#1483](https://github.com/kedacore/http-add-on/pull/1483))
- **Interceptor**: Remove configurable `KEDA_HTTP_ENDPOINTS_CACHE_POLLING_INTERVAL_MS` and hardcode EndpointSlice informer resync to 60m ([#1485](https://github.com/kedacore/http-add-on/pull/1485))
- **Scaler**: Remove unused `KEDA_HTTP_SCALER_DEPLOYMENT_INFORMER_RSYNC_PERIOD` env var ([#1533](https://github.com/kedacore/http-add-on/pull/1533))

### Other

- **Interceptor**: Remove unused `CurrentNamespace` field and `KEDA_HTTP_CURRENT_NAMESPACE` env var from interceptor config ([#1484](https://github.com/kedacore/http-add-on/pull/1484))

## v0.12.2

### Improvements

- **Interceptor**: Increase default connection pool sizes for higher throughput ([#1469](https://github.com/kedacore/http-add-on/pull/1469))

### Fixes

- **Interceptor**: Fix health probes failing when HTTPScaledObject has no hosts configured ([#1447](https://github.com/kedacore/http-add-on/issues/1447))
- **Interceptor**: Rework dial retry to tolerate slow Service IP propagation and add `KEDA_HTTP_DIAL_RETRY_TIMEOUT` ([#1449](https://github.com/kedacore/http-add-on/issues/1449))
- **Interceptor**: Set endpoint informer resync default to 1s to suppress warning ([#1455](https://github.com/kedacore/http-add-on/issues/1455))

## v0.12.1

### Fixes

- **Interceptor**: Preserve `X-Forwarded-Proto` and `X-Forwarded-Host` headers from upstream proxies ([#1432](https://github.com/kedacore/http-add-on/issues/1432))

## v0.12.0

### Breaking Changes

- **Operator**: Migrate HTTPScaledObject status conditions to standard `metav1.Condition` type ([#1409](https://github.com/kedacore/http-add-on/issues/1409))

### New

- **General**: Add environment variables for leader election timing configuration ([#1365](https://github.com/kedacore/http-add-on/pull/1365))
- **General**: Add multi-level wildcard host matching for HTTPScaledObject routing ([#281](https://github.com/kedacore/http-add-on/issues/281))

### Improvements

- **General**: Make interceptor request logging optional ([#1375](https://github.com/kedacore/http-add-on/pull/1375))
- **Interceptor**: Add support for full-duplex HTTP1.1 ([#1386](https://github.com/kedacore/http-add-on/pull/1386))
- **Interceptor**: Route requests by HTTP header matching ([#1177](https://github.com/kedacore/http-add-on/issues/1177))
- **Interceptor**: Significant performance improvements ([#1403](https://github.com/kedacore/http-add-on/issues/1403))

### Fixes

- **Interceptor**: Decouple connection retry backoff from TCP dial timeout for faster cold starts ([#1385](https://github.com/kedacore/http-add-on/issues/1385))
- **Operator**: Fix conflict errors when updating HTTPScaledObject status ([#1402](https://github.com/kedacore/http-add-on/issues/1402))
- **Operator**: Prevent duplicate Ready conditions in HTTPScaledObject status by matching on Type instead of Reason ([#1390](https://github.com/kedacore/http-add-on/issues/1390))

### Deprecations

None

### Other

- **General**: Fix Makefile to support spaces in project base path ([#1392](https://github.com/kedacore/http-add-on/issues/1392))
- **General**: Get rid of kube-rbac-proxy ([#1369](https://github.com/kedacore/http-add-on/pull/1369))
- **General**: Update OpenTelemetry semconv version to v1.37.0 ([#1407](https://github.com/kedacore/http-add-on/issues/1407))
- **CI**: Replace stale bot with official GitHub Actions stale action ([#1398](https://github.com/kedacore/http-add-on/issues/1398))
- **CI**: Use GitHub-hosted ARM64 runners for e2e tests ([#1388](https://github.com/kedacore/http-add-on/issues/1388))
- **DevContainer**: Fix devcontainer build by updating deprecated Go tools ([#1347](https://github.com/kedacore/http-add-on/issues/1347))

## v0.11.1

### Improvements

- **General**: Updated k8s versions ([#1351](https://github.com/kedacore/http-add-on/pull/1351))
- **General**: Updated KEDA versions ([#1353](https://github.com/kedacore/http-add-on/pull/1353))

## v0.11.0

### Breaking Changes

- **General**: Migrate from deprecated `v1.Endpoints` to `discoveryv1.EndpointSlices` ([#1297](https://github.com/kedacore/http-add-on/issues/1297))

### New

- **General**: Add configurable tracing support to the interceptor proxy ([#1021](https://github.com/kedacore/http-add-on/pull/1021))
- **General**: Add failover service on cold-start ([#1280](https://github.com/kedacore/http-add-on/pull/1280))
- **General**: Add possibility to skip TLS verification for upstreams in interceptor ([#1307](https://github.com/kedacore/http-add-on/pull/1307))
- **General**: Allow using HSO and SO with different names ([#1293](https://github.com/kedacore/http-add-on/issues/1293))
- **General**: Support profiling for KEDA components ([#1308](https://github.com/kedacore/http-add-on/issues/1308))

### Improvements

- **General**: License compliance monitored with FOSSA ([#1423](https://github.com/kedacore/http-add-on/pull/1423))
- **Interceptor**: Support HTTPScaledObject scoped timeout ([#813](https://github.com/kedacore/http-add-on/issues/813))

### Other

- **Documentation**: Correct the service name used in the walkthrough documentation ([#1244](https://github.com/kedacore/http-add-on/pull/1244))

## v0.10.0

### New

- **General**: Fix infrastructure crashes when deleting ScaledObject while scaling ([#1245](https://github.com/kedacore/http-add-on/issues/1245))
- **General**: Fix kubectl active printcolumn ([#1211](https://github.com/kedacore/http-add-on/issues/1211))
- **General**: Support InitialCooldownPeriod for HTTPScaledObject ([#1213](https://github.com/kedacore/http-add-on/issues/1213))

### Other

- **Documentation**: Correct the service name used in the walkthrough documentation ([#1244](https://github.com/kedacore/http-add-on/pull/1244))

## v0.9.0

### Breaking Changes

- **General**: Drop support for deprecated field `spec.scaleTargetRef.deployment` ([#1061](https://github.com/kedacore/http-add-on/issues/1061))

### New

- **General**: Support portName in HTTPScaledObject service scaleTargetRef ([#1174](https://github.com/kedacore/http-add-on/issues/1174))
- **General**: Support setting multiple TLS certs for different domains on the interceptor proxy ([#1116](https://github.com/kedacore/http-add-on/issues/1116))
- **Interceptor**: Add support for for AWS ELB healthcheck probe ([#1198](https://github.com/kedacore/http-add-on/issues/1198))

### Fixes

- **General**: Align the interceptor metrics env var configuration with the OTEL spec ([#1031](https://github.com/kedacore/http-add-on/issues/1031))
- **General**: Include trailing 0 window buckets in RPS calculation ([#1075](https://github.com/kedacore/http-add-on/issues/1075))

### Other

- **General**: Sign images with Cosign ([#1062](https://github.com/kedacore/http-add-on/issues/1062))

## v0.8.0

### New

- **General**: Add configurable TLS on the wire support to the interceptor proxy ([#907](https://github.com/kedacore/http-add-on/issues/907))
- **General**: Add support for collecting metrics using a Prometheus compatible endpoint or by sending metrics to an OpenTelemetry's HTTP endpoint ([#910](https://github.com/kedacore/http-add-on/issues/910))
- **General**: Propagate HTTPScaledObject labels and annotations to ScaledObject ([#840](https://github.com/kedacore/http-add-on/issues/840))
- **General**: Provide support for allowing HTTP scaler to work alongside other core KEDA scalers ([#489](https://github.com/kedacore/http-add-on/issues/489))
- **General**: Support aggregation windows ([#882](https://github.com/kedacore/http-add-on/issues/882))

### Fixes

- **General**: Ensure operator is aware about changes on underlying ScaledObject ([#900](https://github.com/kedacore/http-add-on/issues/900))

### Deprecations

You can find all deprecations in [this overview](https://github.com/kedacore/http-add-on/labels/breaking-change) and [join the discussion here](https://github.com/kedacore/http-add-on/discussions/categories/deprecations).

- **General**: Deprecated `targetPendingRequests` in favor of `spec.scalingMetric.*.targetValue` ([#959](https://github.com/kedacore/http-add-on/discussions/959))

### Other

- **General**: Align with the new format of Ingress in the example demo ([#979](https://github.com/kedacore/http-add-on/pull/979))
- **General**: Unify loggers ([#958](https://github.com/kedacore/http-add-on/issues/958))

## v0.7.0

### Breaking Changes

- **General**: `host` field has been removed in favor of `hosts` in `HTTPScaledObject` ([#552](https://github.com/kedacore/http-add-on/issues/552)|[#888](https://github.com/kedacore/http-add-on/pull/888))

### New

- **General**: Support any resource which implements `/scale` subresource ([#438](https://github.com/kedacore/http-add-on/issues/438))

### Improvements

- **General**: Improve Scaler reliability adding probes and 3 replicas ([#870](https://github.com/kedacore/http-add-on/issues/870))

### Fixes

- **General**: Add new user agent probe ([#862](https://github.com/kedacore/http-add-on/issues/862))
- **General**: Fix external scaler getting into bad state when retrieving queue lengths fails. ([#870](https://github.com/kedacore/http-add-on/issues/870))
- **General**: Increase ScaledObject polling interval to 15 seconds ([#799](https://github.com/kedacore/http-add-on/issues/799))
- **General**: Set forward request RawPath to original request RawPath ([#864](https://github.com/kedacore/http-add-on/issues/864))

### Deprecations

You can find all deprecations in [this overview](https://github.com/kedacore/http-add-on/labels/breaking-change) and [join the discussion here](https://github.com/kedacore/http-add-on/discussions/categories/deprecations).

New deprecation(s):

- **General**: Deprecated `KEDA_HTTP_DEPLOYMENT_CACHE_POLLING_INTERVAL_MS` in favor of `KEDA_HTTP_ENDPOINTS_CACHE_POLLING_INTERVAL_MS` ([#438](https://github.com/kedacore/http-add-on/issues/438))

### Other

- **General**: Bump golang version ([#853](https://github.com/kedacore/http-add-on/pull/853))

## v0.6.0

### New

- **General**: Add manifests to deploy the Add-on ([#716](https://github.com/kedacore/http-add-on/issues/716))

### Improvements

- **Scaler**: Decrease memory usage by allowing increasing stream interval configuration ([#745](https://github.com/kedacore/http-add-on/pull/745))

### Fixes

- **Interceptor**: Add support for streaming responses ([#743](https://github.com/kedacore/http-add-on/issues/743))
- **Interceptor**: Fatal error: concurrent map iteration and map write ([#726](https://github.com/kedacore/http-add-on/issues/726))
- **Interceptor**: Keep original Host in the Host header ([#331](https://github.com/kedacore/http-add-on/issues/331))
- **Interceptor**: Provide graceful shutdown for http servers on SIGINT and SIGTERM ([#731](https://github.com/kedacore/http-add-on/issues/731))
- **Operator**: Remove ScaledObject `name` & `app` custom labels ([#717](https://github.com/kedacore/http-add-on/issues/717))
- **Scaler**: Provide graceful shutdown for grpc server on SIGINT and SIGTERM ([#731](https://github.com/kedacore/http-add-on/issues/731))
- **Scaler**: Reimplement custom interceptor metrics ([#718](https://github.com/kedacore/http-add-on/issues/718))

### Deprecations

You can find all deprecations in [this overview](https://github.com/kedacore/http-add-on/labels/breaking-change) and [join the discussion here](https://github.com/kedacore/http-add-on/discussions/categories/deprecations).

New deprecation(s):

- **General**: `host` field deprecated in favor of `hosts` in `HTTPScaledObject` ([#552](https://github.com/kedacore/http-add-on/issues/552))

### Other

- **General**: Adding a changelog validating script to check for formatting and order ([#761](https://github.com/kedacore/http-add-on/pull/761))
- **General**: Skip not required CI checks on PRs on new commits ([#801](https://github.com/kedacore/http-add-on/pull/801))

## v0.5.0

### Breaking Changes

None.

### New

- **General**: Log incoming requests using the Combined Log Format ([#669](https://github.com/kedacore/http-add-on/pull/669))
- **Routing**: Add multi-host support to `HTTPScaledObject` ([#552](https://github.com/kedacore/http-add-on/issues/552))
- **Routing**: Support path-based routing ([#338](https://github.com/kedacore/http-add-on/issues/338))

### Improvements

- **General**: Automatically tag Docker image with commit SHA ([#567](https://github.com/kedacore/http-add-on/issues/567))
- **Operator**: Migrate project to Kubebuilder v3 ([#625](https://github.com/kedacore/http-add-on/issues/625))
- **RBAC**: Introduce fine-grained permissions per component and reduce required permissions ([#612](https://github.com/kedacore/http-add-on/issues/612))
- **Routing**: New routing table implementation that relies on the live state of HTTPScaledObjects on the K8s Cluster instead of a ConfigMap that is updated periodically ([#605](https://github.com/kedacore/http-add-on/issues/605))

### Fixes

- **General**: Changes to HTTPScaledObjects now take effect ([#605](https://github.com/kedacore/http-add-on/issues/605))
- **General**: HTTPScaledObject is the owner of the underlying ScaledObject ([#703](https://github.com/kedacore/http-add-on/issues/703))
- **Controller**: Use kedav1alpha1.ScaledObject default values ([#607](https://github.com/kedacore/http-add-on/issues/607))
- **Routing**: Lookup host without port ([#608](https://github.com/kedacore/http-add-on/issues/608))

### Deprecations

You can find all deprecations in [this overview](https://github.com/kedacore/http-add-on/labels/breaking-change) and [join the discussion here](https://github.com/kedacore/http-add-on/discussions/categories/deprecations).

New deprecation(s):

- **General**: `host` field deprecated in favor of `hosts` in `HTTPScaledObject` ([#552](https://github.com/kedacore/http-add-on/issues/552))

Previously announced deprecation(s):

- None.

### Other

- **General**: Use kubernetes e2e images for e2e test and samples ([#665](https://github.com/kedacore/http-add-on/issues/665))
- **e2e tests**: Use the same e2e system as in core ([#686](https://github.com/kedacore/http-add-on/pull/686))
