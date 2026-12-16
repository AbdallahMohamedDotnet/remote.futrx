package daytona

import (
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
)

// Secret is a credential. Printing it in any form, logging it, or encoding
// it as JSON shows Redacted. Only Reveal returns the text.
type Secret string

// Connection is the Daytona account Remote uses. Its key is a Secret, so a
// Connection can be printed or logged without leaking it.
type Connection struct {
	APIURL    string
	APIKey    Secret
	ProjectID string
	// CheckedAt is when the connection last passed verification, in unix
	// milliseconds, or zero when it never did.
	CheckedAt int64
}

// ConnectionInfo is what the API reports about the connection. It never
// holds the key, only whether one is saved and its last characters.
type ConnectionInfo struct {
	APIURL     string `json:"apiUrl"`
	ProjectID  string `json:"projectId,omitempty"`
	KeySet     bool   `json:"keySet"`
	KeyHint    string `json:"keyHint,omitempty"`
	InstanceID string `json:"instanceId"`
	CheckedAt  int64  `json:"checkedAt,omitempty"`
	// ModelKeys lists both providers, anthropic first, whether or not a key
	// is set. SSHHostKeys lists the gateways Daytona named for this address.
	ModelKeys   []ModelKeyInfo `json:"modelKeys"`
	SSHHostKeys []HostKeyInfo  `json:"sshHostKeys"`
}

// TestResult is the outcome of checking the connection against Daytona.
type TestResult struct {
	OK                 bool     `json:"ok"`
	Reason             string   `json:"reason,omitempty"`
	ProjectID          string   `json:"projectId,omitempty"`
	ProjectName        string   `json:"projectName,omitempty"`
	MissingPermissions []string `json:"missingPermissions"`
	CheckedAt          int64    `json:"checkedAt"`
}

// Disconnection is the outcome of removing the connection. RemainingSecrets
// names the model key secrets Daytona was not confirmed to have deleted; they
// must be deleted in Daytona.
type Disconnection struct {
	RemainingSecrets []string `json:"remainingSecrets"`
}

// ConnectionUpdate is a change to the connection. A nil field keeps what is
// saved.
type ConnectionUpdate struct {
	APIURL *string `json:"apiUrl"`
	APIKey *string `json:"apiKey"`
}

// String hides the credential.
func (Secret) String() string { return Redacted }

// GoString hides the credential.
func (Secret) GoString() string { return Redacted }

// Format hides the credential for every formatting verb.
func (Secret) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(Redacted)) }

// LogValue hides the credential from structured logs.
func (Secret) LogValue() slog.Value { return slog.StringValue(Redacted) }

// MarshalJSON hides the credential from JSON.
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"` + Redacted + `"`), nil }

// MarshalText hides the credential from text encodings.
func (Secret) MarshalText() ([]byte, error) { return []byte(Redacted), nil }

// Reveal returns the credential. Only the storage and the Daytona adapter
// call it.
func (s Secret) Reveal() string { return string(s) }

// Hint returns the last characters of the credential, or nothing when it is
// too short for them to be safe to show.
func (s Secret) Hint() string {
	if len(s) < KeyHintMinLength {
		return ""
	}
	return string(s[len(s)-KeyHintLength:])
}

// Info describes the connection for the API: whether a key is saved and,
// for a long enough key, its last characters. instanceID is the
// installation's identifier.
func (c Connection) Info(instanceID string) ConnectionInfo {
	info := ConnectionInfo{
		APIURL: c.APIURL, ProjectID: c.ProjectID, CheckedAt: c.CheckedAt,
		ModelKeys: []ModelKeyInfo{}, SSHHostKeys: []HostKeyInfo{},
	}
	if c.APIKey != "" {
		info.KeySet = true
		info.InstanceID = instanceID
		info.KeyHint = c.APIKey.Hint()
	}
	return info
}

// NormalizeAPIURL returns the canonical form of a Daytona API address: https
// only, with plain http allowed for a loopback host, and no credentials,
// query, or fragment. The scheme and host are lower case, a default port and
// a trailing slash are dropped, and a path prefix is kept. An empty address
// is Daytona Cloud's.
func NormalizeAPIURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultAPIURL, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.User != nil || parsed.Opaque != "" || parsed.RawQuery != "" ||
		parsed.ForceQuery || parsed.Fragment != "" || strings.Contains(raw, "#") || parsed.Hostname() == "" {
		return "", fmt.Errorf("%w: the API address must be an http or https URL with a host, without credentials, query, or fragment", ErrInvalid)
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	switch scheme {
	case "https":
		if port == "443" {
			port = ""
		}
	case "http":
		if !loopbackHost(host) {
			return "", fmt.Errorf("%w: plain http is allowed only for localhost", ErrInvalid)
		}
		if port == "80" {
			port = ""
		}
	default:
		return "", fmt.Errorf("%w: the API address must use https", ErrInvalid)
	}
	authority := host
	if strings.Contains(host, ":") {
		authority = "[" + host + "]"
	}
	if port != "" {
		authority = net.JoinHostPort(host, port)
	}
	return scheme + "://" + authority + strings.TrimRight(parsed.EscapedPath(), "/"), nil
}

// loopbackHost reports whether host is localhost, a name under .localhost, or
// a loopback address.
func loopbackHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ValidKey reports whether key is 8 to 512 printable ASCII characters.
func ValidKey(key string) bool {
	if len(key) < MinKeyLength || len(key) > MaxKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}
