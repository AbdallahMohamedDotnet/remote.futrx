// Command daytona-fake serves the in-memory Daytona stand-in on a loopback
// address, so Remote can be pointed at it for development without a Daytona
// account. Nothing it holds is real, and it refuses to listen anywhere but
// the loopback interface.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/pkg/daytonatest"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8099", "loopback address to listen on")
	seed := flag.Int("seed", 0, "number of sandboxes made by another installation to start with")
	flag.Parse()

	if err := checkLoopback(*addr); err != nil {
		log.Fatalf("daytona-fake: %v", err)
	}
	server := daytonatest.New(daytonatest.Options{Latency: 2 * time.Second})
	for i := 1; i <= *seed; i++ {
		server.Seed(fmt.Sprintf("seeded-%d", i), map[string]string{"futrx.instance": "another-installation"})
	}
	fmt.Printf("Daytona fake listening at http://%s\nAPI key: %s\n", *addr, daytonatest.DefaultKey)
	log.Fatal((&http.Server{Addr: *addr, Handler: server, ReadHeaderTimeout: 10 * time.Second}).ListenAndServe())
}

// checkLoopback returns an error unless addr is a host and port on the
// loopback interface: localhost, 127.0.0.0/8, or ::1. A name that resolves
// elsewhere, an empty host, and a wildcard address are refused.
func checkLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("%q is not a loopback address", addr)
	}
	return nil
}
