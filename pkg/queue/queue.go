package queue

import (
	"sync"
	"sync/atomic"
)

// CountReader represents the size of a virtual HTTP queue, possibly
// distributed across multiple HTTP server processes. It only can access
// the current size of the queue, not any other information about requests.
//
// It is concurrency safe.
type CountReader interface {
	// Current returns the current counts of pending requests.
	Current() (Counts, error)
}

// Counter represents a virtual HTTP queue, possibly distributed across
// multiple HTTP server processes. It can only increase or decrease the
// size of the queue or read the current size of the queue, but not read
// or modify any other information about it.
//
// Both the mutation and read functionality is concurrency safe, but
// the read functionality is point-in-time only.
type Counter interface {
	CountReader
	// Concurrency returns the current pending request count for host,
	// or 0 if host is not tracked.
	Concurrency(host string) int
	// Increase increases the queue size by delta for the given host.
	Increase(host string, delta int) error
	// Decrease decreases the queue size by delta for the given host.
	Decrease(host string, delta int) error
	// EnsureKey ensures that host is represented in this counter.
	EnsureKey(host string)
	// DeactivateKey hides host from exported counts while preserving its
	// underlying counter state for any in-flight requests until it is either
	// re-activated via EnsureKey or deleted via RemoveKey.
	DeactivateKey(host string)
	// RemoveKey tries to remove the given host and its
	// associated counts from the queue. returns true if it existed,
	// false otherwise.
	RemoveKey(host string) bool
}

// Memory implements Counter and CountReader
var (
	_ Counter     = (*Memory)(nil)
	_ CountReader = (*Memory)(nil)
)

// hostEntry holds per-host state: an atomic concurrency counter,
// a monotonically-increasing request counter, and an export-visibility flag.
type hostEntry struct {
	concurrency  atomic.Int64
	requestCount atomic.Int64
	active       atomic.Bool
}

// Memory is a Counter implementation that
// holds the HTTP queue in memory only. Always use
// NewMemory to create one of these.
//
// Hot-path guarantees:
//   - Increase: one sync.Map load + two atomic ops (no global lock).
//   - Decrease: one sync.Map load + one atomic CAS (no global lock).
type Memory struct {
	entries sync.Map // string -> *hostEntry
}

// NewMemory creates a new empty in-memory queue
func NewMemory() *Memory {
	return &Memory{}
}

// Concurrency returns the current pending request count for host,
// or 0 if host is not tracked.
func (r *Memory) Concurrency(host string) int {
	if v, ok := r.entries.Load(host); ok {
		return int(v.(*hostEntry).concurrency.Load())
	}
	return 0
}

// Increase atomically increments the concurrency counter and the
// monotonic request counter for host.
func (r *Memory) Increase(host string, delta int) error {
	if v, ok := r.entries.Load(host); ok {
		entry := v.(*hostEntry)
		entry.concurrency.Add(int64(delta))
		entry.requestCount.Add(int64(delta))
	}
	return nil
}

// Decrease atomically decrements the concurrency counter for host,
// clamped to zero.
func (r *Memory) Decrease(host string, delta int) error {
	if v, ok := r.entries.Load(host); ok {
		entry := v.(*hostEntry)
		for {
			cur := entry.concurrency.Load()
			if cur <= 0 {
				return nil
			}
			newVal := max(0, cur-int64(delta))

			if entry.concurrency.CompareAndSwap(cur, newVal) {
				return nil
			}
		}
	}
	return nil
}

// EnsureKey ensures that host is represented and visible in exported counts.
func (r *Memory) EnsureKey(host string) {
	if v, ok := r.entries.Load(host); ok {
		v.(*hostEntry).active.Store(true)
		return
	}
	entry := &hostEntry{}
	entry.active.Store(true)
	if actual, loaded := r.entries.LoadOrStore(host, entry); loaded {
		actual.(*hostEntry).active.Store(true)
	}
}

// DeactivateKey hides host from exported counts while keeping its counter state.
func (r *Memory) DeactivateKey(host string) {
	if v, ok := r.entries.Load(host); ok {
		v.(*hostEntry).active.Store(false)
	}
}

// RemoveKey tries to remove the given host and its associated counts
// from the queue. Returns true if it existed, false otherwise.
func (r *Memory) RemoveKey(host string) bool {
	_, existed := r.entries.LoadAndDelete(host)
	return existed
}

// Current returns the current size of the queue for all active keys.
func (r *Memory) Current() (Counts, error) {
	cts := Counts{}
	r.entries.Range(func(k, v any) bool {
		entry := v.(*hostEntry)
		if !entry.active.Load() {
			return true
		}

		key := k.(string)
		cts[key] = Count{
			Concurrency:  int(entry.concurrency.Load()),
			RequestCount: entry.requestCount.Load(),
		}
		return true
	})
	return cts, nil
}
