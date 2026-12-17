package daytona

import (
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Repository describes a host checkout. Unpushed uses the last known origin
// tracking refs, without fetching or contacting the remote.
type Repository struct {
	Origin   string `json:"origin"`
	Branch   string `json:"branch"`
	Commit   string `json:"commit"`
	Dirty    bool   `json:"dirty"`
	Unpushed bool   `json:"unpushed"`
	Problem  string `json:"problem,omitempty"`
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var repositoryPath = regexp.MustCompile(`^/[a-zA-Z0-9._~/-]+$`)
var branchName = regexp.MustCompile(`^[a-zA-Z0-9_+][a-zA-Z0-9_+./-]*$`)
var commitID = regexp.MustCompile(`^([0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// RepositoryOrigin strips userinfo and permits HTTPS on the default port
// (including explicit 443). Only tests may opt into loopback servers.
func RepositoryOrigin(raw string, allowLoopback bool) string {
	if len(raw) > 2048 || strings.ContainsAny(raw, "?#\"'\\") || strings.Contains(strings.ToLower(raw), "%0a") || strings.Contains(strings.ToLower(raw), "%0d") {
		return ""
	}
	for _, c := range raw {
		if c <= 32 || c >= 127 {
			return ""
		}
	}
	u, err := url.Parse(raw)
	if err != nil || strings.HasSuffix(u.Host, ":") || u.RawPath != "" || !repositoryPath.MatchString(u.Path) {
		return ""
	}
	for _, part := range strings.Split(strings.TrimSuffix(u.Path[1:], "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return ""
		}
	}
	u.User = nil
	host := strings.ToLower(u.Hostname())
	if allowLoopback && (host == "localhost" || net.ParseIP(host).IsLoopback()) && (u.Scheme == "http" || u.Scheme == "https") {
		return u.String()
	}
	if strings.ContainsAny(u.Host, "[]") || u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") || len(host) > 253 || !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !dnsLabel.MatchString(label) {
			return ""
		}
	}
	// A numeric final label can be interpreted as an abbreviated IP address.
	last := labels[len(labels)-1]
	if last[0] < 'a' || last[0] > 'z' {
		return ""
	}
	return u.String()
}

// ValidRepositoryBranch restricts Git branch names to shell-safe characters.
// A detached checkout is represented separately by an empty branch.
func ValidRepositoryBranch(name string) bool {
	if len(name) > 1024 || !branchName.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") || name == "HEAD" {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part[0] == '.' || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// ValidRepositoryCommit accepts full SHA-1 and SHA-256 object names.
func ValidRepositoryCommit(id string) bool { return commitID.MatchString(id) }
