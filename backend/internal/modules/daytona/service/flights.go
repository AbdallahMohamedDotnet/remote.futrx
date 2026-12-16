package service

import "sync"

// flights tracks the creates running in this process, so a replay of a
// request that is still running is told so, and a reservation that is still
// being carried out is not released.
type flights struct {
	mu      sync.Mutex
	running map[string]struct{}
}

// newFlights returns an empty set of flights.
func newFlights() *flights {
	return &flights{running: map[string]struct{}{}}
}

// claim marks a create as running in this process. It reports false when the
// create is already running.
func (f *flights) claim(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, running := f.running[id]; running {
		return false
	}
	f.running[id] = struct{}{}
	return true
}

// release marks a create as no longer running in this process.
func (f *flights) release(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.running, id)
}

// busy reports whether a create is running in this process.
func (f *flights) busy(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, running := f.running[id]
	return running
}
