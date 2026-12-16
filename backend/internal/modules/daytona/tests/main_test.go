package tests

import (
	"fmt"
	"log"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"
)

// proof is what the suite produced that could leak a key: response bodies,
// audit entries, log output, error texts, and state files. TestMain scans it
// for every key the suite used once all tests have run.
type proof struct {
	mu      sync.Mutex
	items   []string
	secrets map[string]bool
}

// evidence is the suite's one collection of proof.
var evidence = &proof{secrets: map[string]bool{}}

// add keeps text produced by a flow, named by kind.
func (p *proof) add(kind, text string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.items = append(p.items, kind+": "+text)
}

// secret registers a key that must never appear in the proof.
func (p *proof) secret(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.secrets[key] = true
}

// leaks lists the proof that holds a registered key.
func (p *proof) leaks() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var found []string
	for _, item := range p.items {
		for secret := range p.secrets {
			if strings.Contains(item, secret) {
				kind, _, _ := strings.Cut(item, ":")
				found = append(found, kind)
			}
		}
	}
	return found
}

// has reports whether any proof holds text.
func (p *proof) has(text string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, item := range p.items {
		if strings.Contains(item, text) {
			return true
		}
	}
	return false
}

// Write lets the proof stand in for the log output.
func (p *proof) Write(raw []byte) (int, error) {
	p.add("log", string(raw))
	return len(raw), nil
}

// TestMain sends log output to the proof, runs the suite, and fails it when
// any key shows up in what the suite produced.
func TestMain(m *testing.M) {
	log.SetOutput(evidence)
	slog.SetDefault(slog.New(slog.NewTextHandler(evidence, &slog.HandlerOptions{Level: slog.LevelDebug})))
	code := m.Run()
	if found := evidence.leaks(); len(found) > 0 && code == 0 {
		fmt.Fprintf(os.Stderr, "an API key appeared in: %v\n", found)
		code = 1
	}
	os.Exit(code)
}
