package tests

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// gatewayHost is where the suite's SSH servers listen.
const gatewayHost = "127.0.0.1"

// sshServer is a real SSH server that presents host keys and lets nobody in.
// It is what a Daytona gateway looks like to the host key reader.
type sshServer struct {
	t           *testing.T
	listener    net.Listener
	mu          sync.Mutex
	signers     []ssh.Signer
	silent      bool
	connections atomic.Int64
}

// newSigner returns a new ed25519 host key.
func newSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// newRSASigner returns a new RSA host key.
func newRSASigner(t *testing.T) ssh.Signer {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// newSSHServer starts a server that presents signers and stops with the test.
func newSSHServer(t *testing.T, signers ...ssh.Signer) *sshServer {
	t.Helper()
	listener, err := net.Listen("tcp", gatewayHost+":0")
	if err != nil {
		t.Fatal(err)
	}
	server := &sshServer{t: t, listener: listener, signers: signers}
	t.Cleanup(server.close)
	go server.serve()
	return server
}

// serve answers connections until the listener closes.
func (s *sshServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.connections.Add(1)
		go s.handle(conn)
	}
}

// handle runs the server side of one handshake, which ends when the client
// leaves, or says nothing at all when the server is silent.
func (s *sshServer) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	s.mu.Lock()
	signers, silent := append([]ssh.Signer(nil), s.signers...), s.silent
	s.mu.Unlock()
	if silent {
		time.Sleep(10 * time.Second)
		return
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
			return nil, errors.New("no access")
		},
	}
	for _, signer := range signers {
		config.AddHostKey(signer)
	}
	if server, _, _, err := ssh.NewServerConn(conn, config); err == nil {
		_ = server.Close()
	}
}

// setKeys changes the host keys the server presents from now on.
func (s *sshServer) setKeys(signers ...ssh.Signer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signers = signers
}

// rotate presents a new ed25519 key from now on.
func (s *sshServer) rotate() { s.setKeys(newSigner(s.t)) }

// goSilent makes the server accept connections and never answer.
func (s *sshServer) goSilent() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.silent = true
}

// close stops the server.
func (s *sshServer) close() { _ = s.listener.Close() }

// port is the TCP port the server listens on.
func (s *sshServer) port() int { return s.listener.Addr().(*net.TCPAddr).Port }

// fingerprint is the SHA256 fingerprint of the server's first host key.
func (s *sshServer) fingerprint() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ssh.FingerprintSHA256(s.signers[0].PublicKey())
}

// seen is how many connections the server accepted.
func (s *sshServer) seen() int64 { return s.connections.Load() }
