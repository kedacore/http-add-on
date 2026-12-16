package queue

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	hostName = "host1"
)

func TestCurrent(t *testing.T) {
	r := require.New(t)
	memory := NewMemory()
	host := hostName
	memory.EnsureKey(host)

	err := memory.Increase(host, 1)
	r.NoError(err)
	current, err := memory.Current()
	r.NoError(err)
	r.Equal(1, current[host].Concurrency)
	r.Equal(int64(1), current[host].RequestCount)

	err = memory.Increase(host, 1)
	r.NoError(err)
	err = memory.Increase(host, 1)
	r.NoError(err)
	current2, err := memory.Current()
	r.NoError(err)
	r.Equal(3, current2[host].Concurrency)
	r.Equal(int64(3), current2[host].RequestCount)
}

func TestDecreaseClamp(t *testing.T) {
	r := require.New(t)
	memory := NewMemory()
	host := hostName
	memory.EnsureKey(host)

	err := memory.Decrease(host, 1)
	r.NoError(err)
	current, err := memory.Current()
	r.NoError(err)
	r.Equal(0, current[host].Concurrency)
}

func TestConcurrency(t *testing.T) {
	r := require.New(t)
	memory := NewMemory()
	host := hostName

	r.Equal(0, memory.Concurrency(host), "untracked host should report 0")

	memory.EnsureKey(host)
	r.Equal(0, memory.Concurrency(host))

	r.NoError(memory.Increase(host, 1))
	r.NoError(memory.Increase(host, 1))
	r.Equal(2, memory.Concurrency(host))

	r.NoError(memory.Decrease(host, 1))
	r.Equal(1, memory.Concurrency(host))
}

func TestRemoveKey(t *testing.T) {
	r := require.New(t)
	memory := NewMemory()
	host := hostName
	memory.EnsureKey(host)

	r.True(memory.RemoveKey(host))
	r.False(memory.RemoveKey(host))

	current, err := memory.Current()
	r.NoError(err)
	r.Empty(current)
}

func TestRequestCountMonotonic(t *testing.T) {
	r := require.New(t)
	memory := NewMemory()
	host := hostName
	memory.EnsureKey(host)

	r.NoError(memory.Increase(host, 1))
	r.NoError(memory.Increase(host, 1))
	r.NoError(memory.Decrease(host, 1))

	current, err := memory.Current()
	r.NoError(err)
	r.Equal(1, current[host].Concurrency)
	r.Equal(int64(2), current[host].RequestCount,
		"RequestCount should keep growing even after Decrease")
}

func TestDeactivateKeyPreservesInFlightAccounting(t *testing.T) {
	memory := NewMemory()
	memory.EnsureKey(hostName)

	if err := memory.Increase(hostName, 1); err != nil {
		t.Fatalf("Increase failed: %v", err)
	}

	// Deactivating hides the route from exported counts while keeping its live state.
	memory.DeactivateKey(hostName)

	hiddenCounts, err := memory.Current()
	if err != nil {
		t.Fatalf("Current failed: %v", err)
	}
	if _, visible := hiddenCounts[hostName]; visible {
		t.Fatalf("expected deactivated key %q to be hidden from Current(), got %+v", hostName, hiddenCounts[hostName])
	}

	// Re-activating restores visibility with the original outstanding concurrency and request count.
	memory.EnsureKey(hostName)

	if err := memory.Increase(hostName, 1); err != nil {
		t.Fatalf("second Increase failed: %v", err)
	}
	if err := memory.Decrease(hostName, 1); err != nil {
		t.Fatalf("Decrease failed: %v", err)
	}

	promotedCounts, err := memory.Current()
	if err != nil {
		t.Fatalf("Current after promotion failed: %v", err)
	}
	got, visible := promotedCounts[hostName]
	if !visible {
		t.Fatalf("expected re-activated key %q to be visible in Current()", hostName)
	}
	if got.Concurrency != 1 {
		t.Errorf("Concurrency = %d, want 1", got.Concurrency)
	}
	if got.RequestCount != 2 {
		t.Errorf("RequestCount = %d, want 2", got.RequestCount)
	}
}
