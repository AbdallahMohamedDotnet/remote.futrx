package service

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// probe caches whether Daytona answers, so a page of users asking for the
// status makes one call a minute.
type probe struct {
	// running lets one probe at a time call Daytona.
	running sync.Mutex
	// generation changes when the connection does, which drops the cache and
	// discards a probe that was already running.
	generation atomic.Uint64
	mu         sync.Mutex
	valid      bool
	reachable  bool
	reason     string
	at         time.Time
	cachedFor  uint64
}

// check returns whether Daytona answered the last probe, calling it again when
// the answer is older than the cache allows. The call outlives the request, so
// a user who goes away does not cache a failure.
func (p *probe) check(ctx context.Context, now time.Time, call func(context.Context) error) (bool, string) {
	p.running.Lock()
	defer p.running.Unlock()
	generation := p.generation.Load()
	p.mu.Lock()
	if p.valid && p.cachedFor == generation && now.Sub(p.at) < daytona.StatusProbeTTL {
		reachable, reason := p.reachable, p.reason
		p.mu.Unlock()
		return reachable, reason
	}
	p.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.StatusProbeTimeout)
	defer cancel()
	err := call(probeCtx)
	reachable, reason := err == nil, ""
	if err != nil {
		reason = reasonFor(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.generation.Load() == generation {
		p.valid, p.reachable, p.reason, p.at, p.cachedFor = true, reachable, reason, now, generation
	}
	return reachable, reason
}

// reset drops the cached answer, because the connection changed.
func (p *probe) reset() {
	p.generation.Add(1)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.valid = false
}
