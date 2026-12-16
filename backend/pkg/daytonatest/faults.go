package daytonatest

import (
	"net/http"
	"path"
	"strconv"
	"time"
)

// Mode says what a fault does.
type Mode int

const (
	// Respond answers the request with Status instead of handling it.
	Respond Mode = iota
	// Drop handles the request, then closes the connection without answering,
	// so the caller cannot tell the work was done.
	Drop
	// Delay handles the request, then waits before answering.
	Delay
)

// Fault makes the next Count requests that match Method and Path fail. Path
// may use * for one path segment. A Count of zero means one.
type Fault struct {
	Method string
	Path   string
	Count  int
	Mode   Mode
	// Status, Code, and RetryAfter shape a Respond fault. Default 500.
	Status     int
	Code       string
	RetryAfter int
	// Wait is how long a Delay fault holds the answer.
	Wait time.Duration
}

// fault is a Fault with its remaining count.
type fault struct {
	Fault
	left int
}

// Inject adds a fault.
func (s *Server) Inject(f Fault) {
	if f.Count == 0 {
		f.Count = 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, &fault{Fault: f, left: f.Count})
}

// ClearFaults removes every fault that has not fired.
func (s *Server) ClearFaults() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = nil
}

// takeFault finds the first fault that matches and uses one of its counts.
// The caller holds the lock.
func (s *Server) takeFault(method, requestPath string) *fault {
	for i, f := range s.faults {
		if f.Method != "" && f.Method != method {
			continue
		}
		if ok, _ := path.Match(f.Path, requestPath); !ok {
			continue
		}
		f.left--
		if f.left <= 0 {
			s.faults = append(s.faults[:i], s.faults[i+1:]...)
		}
		return f
	}
	return nil
}

// write answers a Respond fault.
func (f *fault) write(w http.ResponseWriter) {
	status, code := f.Status, f.Code
	if status == 0 {
		status = http.StatusInternalServerError
	}
	if code == "" {
		code = defaultCode(status)
	}
	if f.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(f.RetryAfter))
	}
	writeError(w, status, code, "injected fault")
}

// afterAccept applies a Drop or Delay fault once the work is done.
func (f *fault) afterAccept(w http.ResponseWriter, r *http.Request) {
	switch f.Mode {
	case Delay:
		select {
		case <-time.After(f.Wait):
		case <-r.Context().Done():
		}
	case Drop:
		if hijacker, ok := w.(http.Hijacker); ok {
			if conn, _, err := hijacker.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		panic(http.ErrAbortHandler)
	}
}

// defaultCode names the error code for a status.
func defaultCode(status int) string {
	switch status {
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	case http.StatusServiceUnavailable:
		return "SERVICE_UNAVAILABLE"
	case http.StatusBadGateway:
		return "BAD_GATEWAY"
	case http.StatusPaymentRequired:
		return "PROJECT_BUDGET_EXCEEDED"
	}
	return "INTERNAL_SERVER_ERROR"
}
