package main

import "testing"

// The fake listens only on the loopback interface.
func TestCheckLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8099", "localhost:8099", "[::1]:8099", "127.1.2.3:80"} {
		if err := checkLoopback(addr); err != nil {
			t.Errorf("checkLoopback(%q) = %v, want nil", addr, err)
		}
	}
	for _, addr := range []string{
		":8099", "0.0.0.0:8099", "[::]:8099", "192.168.1.5:8099", "10.0.0.1:1", "example.com:80",
		"8099", "127.0.0.1", "", "localhost", "[fe80::1]:80",
	} {
		if err := checkLoopback(addr); err == nil {
			t.Errorf("checkLoopback(%q) = nil, want a refusal", addr)
		}
	}
}
