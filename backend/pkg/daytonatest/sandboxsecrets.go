package daytonatest

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
)

// attachment is a project secret attached to a sandbox, and the environment
// variable it is injected under.
type attachment struct {
	name, env string
}

// attachmentJSON is one entry of a request's list of secrets: a name, or an
// object with a name and a variable.
type attachmentJSON struct {
	Name string  `json:"name"`
	Env  *string `json:"env"`
}

// UnmarshalJSON reads a bare name or an object.
func (a *attachmentJSON) UnmarshalJSON(raw []byte) error {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		a.Name = name
		return nil
	}
	type plain attachmentJSON
	var object plain
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&object); err != nil {
		return err
	}
	*a = attachmentJSON(object)
	return nil
}

// attachments reads a request's list of secrets. Every name must be a secret
// of the project, none may repeat, and a secret that is already attached
// keeps its variable: naming another one is refused. An omitted variable is the
// existing one, or the name. The caller holds the lock.
func (s *Server) attachments(raw json.RawMessage, current []attachment) ([]attachment, bool) {
	list := []attachmentJSON{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, false
		}
	}
	out := []attachment{}
	for _, item := range list {
		if _, known := s.secrets[item.Name]; !known || slices.ContainsFunc(out, func(a attachment) bool { return a.name == item.Name }) {
			return nil, false
		}
		env := item.Name
		if i := slices.IndexFunc(current, func(a attachment) bool { return a.name == item.Name }); i >= 0 {
			env = current[i].env
			if item.Env != nil && *item.Env != "" && *item.Env != env {
				return nil, false
			}
		} else if item.Env != nil && *item.Env != "" {
			env = *item.Env
		}
		out = append(out, attachment{name: item.Name, env: env})
	}
	return out, true
}

// sandboxSecrets renders what is attached to a sandbox in the contract's shape.
func sandboxSecrets(sb *sandbox) map[string]any {
	names, bindings := []string{}, []map[string]string{}
	for _, held := range sb.attached {
		names = append(names, held.name)
		bindings = append(bindings, map[string]string{"name": held.name, "env": held.env})
	}
	return map[string]any{
		"secrets": names, "bindings": bindings, "desired_revision": sb.revision,
		"applied_revision": sb.revision, "status": "applied", "capture_status": nil,
	}
}

// etag is the token of the sandbox's current secrets.
func etag(sb *sandbox) string { return `"` + strconv.FormatInt(sb.revision, 10) + `"` }

// getSandboxSecrets handles GET /sandboxes/{id}/secrets.
func (s *Server) getSandboxSecrets(w http.ResponseWriter, id string) {
	if !s.allowed(w, ReadSandboxes) || !s.allowed(w, ReadSecrets) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.sandboxes[id]
	if !ok || s.settle(sb) == "deleted" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such sandbox")
		return
	}
	w.Header().Set("ETag", etag(sb))
	writeJSON(w, http.StatusOK, sandboxSecrets(sb))
}

// setSandboxSecrets handles PUT /sandboxes/{id}/secrets: it replaces
// everything attached, if the If-Match token is the current one.
func (s *Server) setSandboxSecrets(w http.ResponseWriter, r *http.Request, id string) {
	if !s.allowed(w, WriteSandboxes) || !s.allowed(w, ReadSecrets) {
		return
	}
	var req struct {
		Secrets json.RawMessage `json:"secrets"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || req.Secrets == nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the request body is not valid")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.sandboxes[id]
	if !ok || s.settle(sb) == "deleted" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such sandbox")
		return
	}
	match := r.Header.Get("If-Match")
	switch {
	case match == "":
		writeError(w, http.StatusPreconditionRequired, "IF_MATCH_REQUIRED", "If-Match is required")
		return
	case match != etag(sb):
		writeError(w, http.StatusPreconditionFailed, "STALE_SECRETS_REVISION", "the secrets changed since they were read")
		return
	}
	attached, valid := s.attachments(req.Secrets, sb.attached)
	if !valid {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the secrets are not valid")
		return
	}
	sb.attached = attached
	sb.revision++
	w.Header().Set("ETag", etag(sb))
	writeJSON(w, http.StatusAccepted, sandboxSecrets(sb))
}

// Attach attaches a secret to a sandbox out of band, as the Daytona console
// would, under the variable env (the secret's name when empty).
func (s *Server) Attach(sandboxID, name, env string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.sandboxes[sandboxID]
	if !ok {
		return errors.New("no such sandbox")
	}
	if env == "" {
		env = name
	}
	sb.attached = append(slices.DeleteFunc(sb.attached, func(a attachment) bool { return a.name == name }), attachment{name: name, env: env})
	sb.revision++
	return nil
}

// Attachments returns what is attached to a sandbox, by secret name and the
// variable each is injected under.
func (s *Server) Attachments(sandboxID string) map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	if sb, ok := s.sandboxes[sandboxID]; ok {
		for _, held := range sb.attached {
			out[held.name] = held.env
		}
	}
	return out
}
