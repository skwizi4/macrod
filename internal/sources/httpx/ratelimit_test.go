package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

// arrivals is a test server that records when each request reaches it.
type arrivals struct {
	mu    sync.Mutex
	times []time.Time
}

func (a *arrivals) server(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.times = append(a.times, time.Now())
		a.mu.Unlock()
		w.Write([]byte("ok"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// gaps are the spacings between consecutive arrivals.
func (a *arrivals) gaps() []time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	ts := slices.Clone(a.times)
	slices.SortFunc(ts, func(x, y time.Time) int { return x.Compare(y) })
	var out []time.Duration
	for i := 1; i < len(ts); i++ {
		out = append(out, ts[i].Sub(ts[i-1]))
	}
	return out
}

// Slots are interval apart (SEC: ≤ 10 requests per second), also when
// several goroutines reserve at once: on a fixed clock the waits are
// exactly 0, 1, 2… intervals, each taken once. After a pause the next
// request goes at once.
func TestReserveSpacesSlots(t *testing.T) {
	const interval = 40 * time.Millisecond
	t0 := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	c := New(WithInterval(interval))
	const n = 12
	waits := make([]time.Duration, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { waits[i] = c.reserve(t0) })
	}
	wg.Wait()
	slices.Sort(waits)
	for i, w := range waits {
		if want := time.Duration(i) * interval; w != want {
			t.Errorf("wait %d = %s, want %s", i, w, want)
		}
	}
	// Mid-way through the queue: the wait is to the next free slot.
	if w := c.reserve(t0.Add(5*interval + interval/2)); w != n*interval-(5*interval+interval/2) {
		t.Errorf("wait in the queue = %s", w)
	}
	// Long after the queue drained: no wait, the slot after is interval on.
	later := t0.Add(time.Minute)
	if w := c.reserve(later); w != 0 {
		t.Errorf("wait after a pause = %s, want 0", w)
	}
	if w := c.reserve(later); w != interval {
		t.Errorf("next wait = %s, want %s", w, interval)
	}
}

// End to end the client spaces real requests: n requests take at least
// (n−1) intervals. Arrival gaps at the server are not checked: they carry
// network jitter (a 22 ms gap for a 40 ms interval under make check).
func TestIntervalSpacesRequests(t *testing.T) {
	const interval = 40 * time.Millisecond
	for _, tc := range []struct {
		name       string
		goroutines int
		perG       int
	}{
		{"sequential", 1, 5},
		{"concurrent", 6, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var a arrivals
			srv := a.server(t)
			c := New(WithInterval(interval), WithSleep(noSleep))
			start := time.Now()
			var wg sync.WaitGroup
			for range tc.goroutines {
				wg.Go(func() {
					for range tc.perG {
						if _, err := c.Get(context.Background(), srv.URL); err != nil {
							t.Error(err)
						}
					}
				})
			}
			wg.Wait()
			n := tc.goroutines * tc.perG
			if got := len(a.gaps()) + 1; got != n {
				t.Fatalf("%d arrivals, want %d", got, n)
			}
			if min := time.Duration(n-1) * interval; time.Since(start) < min {
				t.Errorf("%d requests took %s, want ≥ %s", n, time.Since(start), min)
			}
		})
	}
}

// The first request is not delayed, and a request waiting for its slot
// gives up when ctx is cancelled without reaching the server.
func TestIntervalFirstImmediateAndCancel(t *testing.T) {
	var a arrivals
	srv := a.server(t)
	c := New(WithInterval(time.Hour), WithSleep(noSleep))

	start := time.Now()
	if _, err := c.Get(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("first request took %s", d)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Get(ctx, srv.URL); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("second request: %v, want deadline exceeded", err)
	}
	if len(a.gaps()) != 0 {
		t.Error("the cancelled request reached the server")
	}
}
