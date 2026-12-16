// Package sshgateway is the Daytona module's reader of SSH host keys. It
// learns the public key a gateway presents without logging in: it stops the
// handshake the moment the server has named its key, so nothing is
// authenticated and no secret is sent.
package sshgateway

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"slices"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// Reader reads the host key a server presents.
type Reader struct {
	dialer net.Dialer
}

// New returns a Reader.
func New() *Reader {
	return &Reader{dialer: net.Dialer{Timeout: daytona.HostKeyTimeout}}
}

// HostKey connects to host and port and returns the key the server presents,
// as "type base64". The type prefer is asked for first when it is a key type
// this reader knows, then ed25519, ecdsa, and rsa. A host certificate is
// refused. ctx bounds the connection and the handshake. Every failure is
// daytona.ErrHostUnreachable, without detail.
func (r *Reader) HostKey(ctx context.Context, host, port, prefer string) (string, error) {
	number, err := strconv.Atoi(port)
	if err != nil || !daytona.ValidPort(number) || host == "" {
		return "", daytona.ErrHostUnreachable
	}
	conn, err := r.dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return "", daytona.ErrHostUnreachable
	}
	defer func() { _ = conn.Close() }()
	// Closing the connection is what ends a handshake that ctx cut short.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(daytona.HostKeyTimeout))
	}

	captured := ""
	config := &ssh.ClientConfig{
		User:              "remote",
		HostKeyAlgorithms: algorithms(prefer),
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			if _, isCertificate := key.(*ssh.Certificate); !isCertificate {
				captured = key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
			}
			// The key is all that is wanted: end the handshake here.
			return fmt.Errorf("host key read")
		},
	}
	// The handshake always ends in the callback's error, so what it returns
	// says nothing; only a captured key does.
	_, _, _, _ = ssh.NewClientConn(conn, conn.RemoteAddr().String(), config)
	if captured == "" {
		return "", daytona.ErrHostUnreachable
	}
	return captured, nil
}

// algorithms lists the host key algorithms to offer, most wanted first: those
// of the type prefer, when it is one this reader knows, then ed25519, ecdsa,
// and rsa. Certificate algorithms are never offered.
func algorithms(prefer string) []string {
	families := [][]string{
		{ssh.KeyAlgoED25519},
		{ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521},
		{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA},
	}
	ordered := []string{}
	for _, family := range families {
		if slices.Contains(family, prefer) {
			ordered = append(ordered, family...)
		}
	}
	for _, family := range families {
		for _, name := range family {
			if !slices.Contains(ordered, name) {
				ordered = append(ordered, name)
			}
		}
	}
	return ordered
}
