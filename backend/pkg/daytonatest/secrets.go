package daytonatest

import (
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The limits Daytona documents for a secret.
const (
	maxSecretNameLength   = 256
	maxSecretValueBytes   = 64 << 10
	maxSecretDomains      = 50
	maxSecretDescription  = 1 << 10
	maxSecretDomainLength = 253
)

// secretNamePattern is Daytona's rule for secret names: a letter or
// underscore, then letters, digits, underscores, or hyphens.
var secretNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// labelPattern is one label of a host name: letters, digits, and inner hyphens.
var labelPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// publicSuffixes are the suffixes a wildcard may not be built on, besides a
// single label such as com. The fake knows only a few.
var publicSuffixes = []string{"co.uk", "com.au", "co.jp", "co.in"}

// secret is a secret the fake holds. Its value is write-only.
type secret struct {
	name        string
	value       string
	domains     []string
	description *string
	created     time.Time
	updated     time.Time
}

// setSecretRequest is the body of a write of a secret. Unknown fields are
// refused.
type setSecretRequest struct {
	AllowedDomains []string `json:"allowed_domains"`
	Description    *string  `json:"description"`
	Value          *string  `json:"value"`
}

// secretItem renders a secret's metadata in the contract's shape. The value
// is never part of it.
func secretItem(item *secret) map[string]any {
	return map[string]any{
		"name": item.name, "allowed_domains": item.domains, "description": item.description,
		"created_at": timestamp(item.created), "updated_at": timestamp(item.updated),
	}
}

// validSecretDomains normalizes a list of allowed hosts as Daytona does:
// lower case, one trailing dot removed, duplicates dropped in order. It
// reports whether the list is acceptable.
func validSecretDomains(domains []string) ([]string, bool) {
	if len(domains) == 0 || len(domains) > maxSecretDomains {
		return nil, false
	}
	cleaned := []string{}
	for _, domain := range domains {
		domain = strings.TrimSuffix(strings.ToLower(domain), ".")
		if !validSecretDomain(domain) {
			return nil, false
		}
		if !slices.Contains(cleaned, domain) {
			cleaned = append(cleaned, domain)
		}
	}
	if slices.Contains(cleaned, "*") && len(cleaned) > 1 {
		return nil, false
	}
	return cleaned, true
}

// validSecretDomain reports whether domain is "*", a host name of at least
// two labels, or "*." over one that is not a public suffix. IP addresses,
// ports, paths, and single labels are refused.
func validSecretDomain(domain string) bool {
	if domain == "*" {
		return true
	}
	host, wildcard := strings.CutPrefix(domain, "*.")
	if host == "" || len(host) > maxSecretDomainLength || net.ParseIP(host) != nil {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !labelPattern.MatchString(label) {
			return false
		}
	}
	if wildcard {
		return len(labels) >= 2 && !slices.Contains(publicSuffixes, host)
	}
	return len(labels) >= 2
}

// setSecret handles PUT /secrets/{name}.
func (s *Server) setSecret(w http.ResponseWriter, r *http.Request, name string) {
	if !s.allowed(w, WriteSecrets) {
		return
	}
	var req setSecretRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || req.Value == nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the request body is not valid")
		return
	}
	domains, valid := validSecretDomains(req.AllowedDomains)
	switch {
	case len(name) > maxSecretNameLength || !secretNamePattern.MatchString(name):
		valid = false
	case *req.Value == "" || len(*req.Value) > maxSecretValueBytes || !utf8.ValidString(*req.Value):
		valid = false
	case req.Description != nil && len(*req.Description) > maxSecretDescription:
		valid = false
	}
	if !valid {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the secret name, value, or allowed domains are not valid")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	existing, found := s.secrets[name]
	if found && r.Header.Get("If-None-Match") == "*" {
		writeError(w, http.StatusPreconditionFailed, "SECRET_ALREADY_EXISTS", "the secret already exists")
		return
	}
	if !found {
		existing = &secret{name: name, created: now}
		s.secrets[name] = existing
	}
	existing.value, existing.domains, existing.updated = *req.Value, domains, now
	if req.Description != nil {
		existing.description = req.Description
	}
	status := http.StatusOK
	if !found {
		status = http.StatusCreated
	}
	writeJSON(w, status, secretItem(existing))
}

// getSecret handles GET /secrets/{name}.
func (s *Server) getSecret(w http.ResponseWriter, name string) {
	if !s.allowed(w, ReadSecrets) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, found := s.secrets[name]
	if !found {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such secret")
		return
	}
	writeJSON(w, http.StatusOK, secretItem(existing))
}

// deleteSecret handles DELETE /secrets/{name}.
func (s *Server) deleteSecret(w http.ResponseWriter, name string) {
	if !s.allowed(w, DeleteSecrets) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, found := s.secrets[name]; !found {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such secret")
		return
	}
	for _, sb := range s.sandboxes {
		if s.settle(sb) == "deleted" {
			continue
		}
		for _, held := range sb.attached {
			if held.name == name {
				writeError(w, http.StatusConflict, "CONFLICT", "a sandbox still references the secret")
				return
			}
		}
	}
	delete(s.secrets, name)
	w.WriteHeader(http.StatusNoContent)
}

// Secret returns the value and the allowed hosts of a stored secret, for tests
// that check what Daytona was given. The API never returns a value.
func (s *Server) Secret(name string) (value string, domains []string, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, found := s.secrets[name]
	if !found {
		return "", nil, false
	}
	return existing.value, slices.Clone(existing.domains), true
}

// SecretNames lists the names of the stored secrets, in no order.
func (s *Server) SecretNames() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(s.secrets))
	for name := range s.secrets {
		names = append(names, name)
	}
	return names
}

// config handles GET /config, which needs no key. It names the SSH gateway
// unless the server has none.
func (s *Server) config(w http.ResponseWriter) {
	body := map[string]any{
		"oidc":            nil,
		"analytics":       nil,
		"billing_enabled": false,
		"version":         "0.0.0-fake",
		"build_sha":       "fake",
	}
	if s.opts.SSHHost != "" {
		body["ssh_gateway"] = map[string]any{"host": s.opts.SSHHost, "port": s.opts.SSHPort}
	}
	writeJSON(w, http.StatusOK, body)
}
