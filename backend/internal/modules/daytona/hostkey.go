package daytona

import (
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/ssh"
)

// HostKey is the SSH host key of one gateway Daytona named, at one Daytona
// address. A key is "type base64", the form of a known_hosts entry. Seen is
// what the server presented last, and only Confirmed, set by an administrator,
// is trusted.
type HostKey struct {
	APIURL      string `json:"apiUrl"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Confirmed   string `json:"confirmed,omitempty"`
	ConfirmedAt int64  `json:"confirmedAt,omitempty"`
	Seen        string `json:"seen,omitempty"`
	SeenAt      int64  `json:"seenAt,omitempty"`
}

// HostKeyInfo is what the API reports about a gateway's host key.
// Fingerprint is the key an administrator is asked to confirm: the one seen
// last while it is pending or changed, else the confirmed one. For a changed
// key, PreviousFingerprint is the confirmed one it replaces.
type HostKeyInfo struct {
	Host                string `json:"host"`
	Port                int    `json:"port"`
	Fingerprint         string `json:"fingerprint"`
	PreviousFingerprint string `json:"previousFingerprint,omitempty"`
	Status              string `json:"status"`
}

// HostKeyConfirmation is an administrator's confirmation of the key shown
// for a gateway, named by its fingerprint.
type HostKeyConfirmation struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Fingerprint string `json:"fingerprint"`
}

// Status is HostKeyPending while nothing is confirmed, HostKeyChanged when
// the server presents a key other than the confirmed one, and HostKeyConfirmed
// otherwise.
func (k HostKey) Status() string {
	switch {
	case k.Confirmed == "":
		return HostKeyPending
	case k.Seen != "" && k.Seen != k.Confirmed:
		return HostKeyChanged
	}
	return HostKeyConfirmed
}

// Fingerprint is the SHA256 fingerprint of the key an administrator is asked
// to confirm: the one seen last while the key is pending or changed, else the
// confirmed one.
func (k HostKey) Fingerprint() string {
	if k.Status() == HostKeyConfirmed {
		return Fingerprint(k.Confirmed)
	}
	return Fingerprint(k.Seen)
}

// Info describes the key for the API.
func (k HostKey) Info() HostKeyInfo {
	info := HostKeyInfo{Host: k.Host, Port: k.Port, Fingerprint: k.Fingerprint(), Status: k.Status()}
	if info.Status == HostKeyChanged {
		info.PreviousFingerprint = Fingerprint(k.Confirmed)
	}
	return info
}

// Fingerprint returns the "SHA256:..." fingerprint of a key in the form
// "type base64", or an empty string when it is not a public key.
func Fingerprint(key string) string {
	_, encoded, found := strings.Cut(key, " ")
	if !found {
		return ""
	}
	blob, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ""
	}
	parsed, err := ssh.ParsePublicKey(blob)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(parsed)
}

// KeyType returns the type of a key in the form "type base64", or an empty
// string when it has none.
func KeyType(key string) string {
	kind, _, _ := strings.Cut(key, " ")
	return kind
}

// ValidHost reports whether host could be the address of an SSH gateway: 1 to
// 253 visible ASCII characters.
func ValidHost(host string) bool { return printable(host, MaxDomainLength) }

// ValidPort reports whether port is a TCP port.
func ValidPort(port int) bool { return port >= 1 && port <= MaxPort }
