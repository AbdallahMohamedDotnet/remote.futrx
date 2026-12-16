package sshexec

import (
	"encoding/base64"
	"fmt"
	"net"
	"path"
	"regexp"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// validHost is a RemoteHost whose every field passed validation: its host
// keys are re-marshalled to "type base64" and its private key parses.
type validHost struct {
	address    string
	port       int
	user       string
	hostKeys   []string
	privateKey []byte
}

var (
	userPattern  = regexp.MustCompile(`^[A-Za-z0-9._~+/=#][A-Za-z0-9._~+/=#-]*$`)
	labelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)
	pathPattern  = regexp.MustCompile(`^[A-Za-z0-9/._-]+$`)
)

// validateHost checks every field of host and returns it in the form the
// generated files use. Errors never include the user or any key.
func validateHost(host service.RemoteHost) (validHost, error) {
	invalid := func(what string) (validHost, error) {
		return validHost{}, fmt.Errorf("%w: %s", ErrInvalidHost, what)
	}
	if !validAddress(host.Address) {
		return invalid("the address is not a host name or IP address")
	}
	if host.Port < 1 || host.Port > 65535 {
		return invalid("the port is out of range")
	}
	if len(host.User) > maxUserLength || !userPattern.MatchString(host.User) {
		return invalid("the user name has unusual characters")
	}
	if len(host.HostKeys) == 0 {
		return invalid("no host key is pinned")
	}
	valid := validHost{address: host.Address, port: host.Port, user: host.User}
	for _, entry := range host.HostKeys {
		line, ok := normalizeHostKey(entry)
		if !ok {
			return invalid("a pinned host key is not a single public key")
		}
		valid.hostKeys = append(valid.hostKeys, line)
	}
	if len(host.PrivateKey) > 0 {
		if _, err := ssh.ParseRawPrivateKey(host.PrivateKey); err != nil {
			return invalid("the private key is not a usable unencrypted key")
		}
		key := string(host.PrivateKey)
		if !strings.HasSuffix(key, "\n") {
			key += "\n"
		}
		valid.privateKey = []byte(strings.ReplaceAll(key, "\r\n", "\n"))
	}
	for _, folder := range []string{host.UserHome, host.Workspace} {
		if !cleanAbsolute(folder) {
			return invalid("the home and workspace must be clean absolute paths")
		}
	}
	return valid, nil
}

// validAddress reports whether address is an IP address or a DNS name made of
// valid labels, not starting with a dash.
func validAddress(address string) bool {
	if address == "" || len(address) > maxAddressLength || strings.HasPrefix(address, "-") {
		return false
	}
	if ip := net.ParseIP(address); ip != nil {
		return !strings.Contains(address, "%")
	}
	for _, label := range strings.Split(address, ".") {
		if len(label) > maxLabelLength || !labelPattern.MatchString(label) {
			return false
		}
	}
	return true
}

// normalizeHostKey parses entry, which must be exactly "type base64" with no
// options, comment, marker, or certificate, and returns it re-marshalled.
func normalizeHostKey(entry string) (string, bool) {
	if strings.ContainsAny(entry, "\r\n\x00") || len(strings.Fields(entry)) != 2 {
		return "", false
	}
	key, comment, options, rest, err := ssh.ParseAuthorizedKey([]byte(entry))
	if err != nil || comment != "" || len(options) > 0 || len(rest) > 0 {
		return "", false
	}
	if _, isCertificate := key.(*ssh.Certificate); isCertificate || strings.Fields(entry)[0] != key.Type() {
		return "", false
	}
	return key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal()), true
}

// cleanAbsolute reports whether p is an absolute path in its cleanest form
// with no NUL or line break.
func cleanAbsolute(p string) bool {
	return path.IsAbs(p) && path.Clean(p) == p && !strings.ContainsAny(p, "\x00\r\n")
}

// safePath reports whether p has only characters that need no quoting in an
// ssh configuration or a shell word.
func safePath(p string) bool {
	return pathPattern.MatchString(p)
}

// sshConfig returns the ssh configuration for host, whose files are in dir.
// Every option that could reach beyond one non-interactive command, or could
// use the server's own identity, agent, or configuration, is turned off.
func sshConfig(dir string, host validHost) string {
	options := []string{
		"HostName " + host.address,
		fmt.Sprintf("Port %d", host.port),
		fmt.Sprintf("User %q", host.user),
		"HostKeyAlias " + hostAlias,
		"StrictHostKeyChecking yes",
		"UserKnownHostsFile " + dir + "/" + knownHostsFile,
		"GlobalKnownHostsFile /dev/null",
		"UpdateHostKeys no",
		"VerifyHostKeyDNS no",
		"CheckHostIP no",
		"CanonicalizeHostname no",
		"BatchMode yes",
		"PasswordAuthentication no",
		"KbdInteractiveAuthentication no",
		"GSSAPIAuthentication no",
		"HostbasedAuthentication no",
		"IdentityAgent none",
		"IdentitiesOnly yes",
	}
	if host.privateKey != nil {
		options = append(options, "IdentityFile "+dir+"/"+identityFile, "PubkeyAuthentication yes")
	} else {
		options = append(options, "PubkeyAuthentication no")
	}
	options = append(options,
		"ForwardAgent no",
		"ForwardX11 no",
		"ClearAllForwardings yes",
		"Tunnel no",
		"PermitLocalCommand no",
		"ProxyCommand none",
		"ProxyJump none",
		"ControlMaster no",
		"ControlPath none",
		"ControlPersist no",
		"RequestTTY no",
		"EscapeChar none",
		"LogLevel ERROR",
		"ConnectTimeout 15",
		"ConnectionAttempts 1",
		"ServerAliveInterval 15",
		"ServerAliveCountMax 3",
		"Compression no",
	)
	return "Host " + hostAlias + "\n    " + strings.Join(options, "\n    ") + "\n"
}

// knownHosts returns the known_hosts file that pins host's keys.
func knownHosts(host validHost) string {
	var b strings.Builder
	for _, key := range host.hostKeys {
		b.WriteString(hostAlias + " " + key + "\n")
	}
	return b.String()
}
