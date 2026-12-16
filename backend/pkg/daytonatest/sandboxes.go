package daytonatest

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// IdempotencyHeader is the header that makes a create safe to repeat. The
// body's idempotency_key field does the same.
const IdempotencyHeader = "Idempotency-Key"

// namePattern is Daytona's rule for sandbox names.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// reservedPrefixes are the name prefixes Daytona keeps for itself.
var reservedPrefixes = []string{"sbx_", "vol_", "fn_", "img_", "snap_", "snap-", "build-", "refs", "by-digest", "prj-", "glb-"}

// chains are the states a sandbox passes through for each action.
var chains = map[string][]string{
	"create": {"pending", "assigned", "booting", "running"},
	"start":  {"booting", "running"},
	"resume": {"booting", "running"},
	"stop":   {"stopping", "stopped"},
	"pause":  {"pausing", "paused"},
	"delete": {"deleting", "deleted"},
}

// sandbox is a sandbox the fake holds.
type sandbox struct {
	id, name   string
	labels     map[string]string
	image      Image
	cpu        float64
	memoryMiB  int64
	diskMiB    int64
	coresMax   float64
	created    time.Time
	updated    time.Time
	status     string
	chain      []string
	chainStart time.Time
	persistent bool
	lifecycle  map[string]any
	indexed    bool
	attached   []attachment
	revision   int64
}

// idempotent is a create that was accepted under a key.
type idempotent struct {
	id   string
	hash string
}

// createRequest is the body of a create. Unknown fields are refused.
type createRequest struct {
	CoresMax             *float64          `json:"cores_max"`
	CPU                  *float64          `json:"cpu"`
	CPUArch              *string           `json:"cpu_arch"`
	CPUType              *string           `json:"cpu_type"`
	CreateTimeoutSeconds *int64            `json:"create_timeout_seconds"`
	Desktop              json.RawMessage   `json:"desktop"`
	DiskMaxMiB           *int64            `json:"disk_max_mib"`
	DiskMiB              *int64            `json:"disk_mib"`
	Env                  map[string]string `json:"env"`
	IdempotencyKey       *string           `json:"idempotency_key"`
	Image                *string           `json:"image"`
	KVM                  *bool             `json:"kvm"`
	Labels               map[string]string `json:"labels"`
	LifecyclePolicy      map[string]any    `json:"lifecycle_policy"`
	MemoryMaxMiB         *int64            `json:"memory_max_mib"`
	MemoryMiB            *int64            `json:"memory_mib"`
	Name                 *string           `json:"name"`
	NetworkPolicy        json.RawMessage   `json:"network_policy"`
	Persistent           *bool             `json:"persistent"`
	Ports                json.RawMessage   `json:"ports"`
	RegionID             *string           `json:"region_id"`
	Secrets              json.RawMessage   `json:"secrets"`
	Spot                 *bool             `json:"spot"`
	User                 *string           `json:"user"`
	Volumes              json.RawMessage   `json:"volumes"`
	WaitSeconds          *int64            `json:"wait_seconds"`
}

// isAction reports whether name is a lifecycle action with its own route.
func isAction(name string) bool {
	return name == "start" || name == "stop" || name == "pause" || name == "resume"
}

// settle brings a sandbox's state up to the clock, and reports the state a
// read sees now. The caller holds the lock.
func (s *Server) settle(sb *sandbox) string {
	if len(sb.chain) == 0 {
		return sb.status
	}
	step := 0
	if s.opts.Latency > 0 {
		step = int(s.now().Sub(sb.chainStart) / s.opts.Latency)
	} else {
		step = len(sb.chain)
	}
	if step >= len(sb.chain) {
		sb.status = sb.chain[len(sb.chain)-1]
		sb.chain = nil
		sb.updated = s.now()
		return sb.status
	}
	return sb.chain[step]
}

// begin starts a state change. The caller holds the lock.
func (s *Server) begin(sb *sandbox, action string) {
	sb.chain = chains[action]
	sb.chainStart = s.now()
	sb.updated = sb.chainStart
}

// view renders a sandbox in the contract's shape. The caller holds the lock.
func (s *Server) view(sb *sandbox) map[string]any {
	status := s.settle(sb)
	policy := map[string]any{"wake_on_request": false}
	for key, value := range sb.lifecycle {
		policy[key] = value
	}
	out := map[string]any{
		"id": sb.id, "name": sb.name, "status": status, "class": "linux", "region_id": "us",
		"cpu": sb.cpu, "cores_max": sb.coresMax, "memory_mib": sb.memoryMiB, "disk_mib": sb.diskMiB,
		"port_map": []any{}, "labels": sb.labels, "persistent": sb.persistent,
		"toolbox_proxy_url": "http://127.0.0.1:1/toolbox/" + sb.id,
		"image":             map[string]any{"id": sb.image.ID, "name": sb.image.Name},
		"created_at":        timestamp(sb.created), "updated_at": timestamp(sb.updated),
		"lifecycle_policy": policy,
	}
	return out
}

// createSandbox handles POST /sandboxes.
func (s *Server) createSandbox(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, WriteSandboxes) {
		return
	}
	var body bytes.Buffer
	_, _ = body.ReadFrom(r.Body)
	var req createRequest
	decoder := json.NewDecoder(bytes.NewReader(body.Bytes()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the request body is not valid: "+err.Error())
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	key := r.Header.Get(IdempotencyHeader)
	if req.IdempotencyKey != nil {
		key = *req.IdempotencyKey
	}
	hash := hashOf(body.Bytes())
	if key != "" {
		if prior, ok := s.idem[key]; ok {
			if prior.hash != hash {
				writeError(w, http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "the key was used for a different request")
				return
			}
			if sb, ok := s.sandboxes[prior.id]; ok {
				s.settle(sb)
				writeJSON(w, http.StatusAccepted, s.operation(sb))
				return
			}
		}
	}
	name := ""
	if req.Name != nil {
		name = *req.Name
	}
	if name == "" || !namePattern.MatchString(name) || hasReservedPrefix(name) {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the sandbox name is not valid")
		return
	}
	for _, other := range s.sandboxes {
		if other.name == name && s.settle(other) != "deleted" {
			writeError(w, http.StatusConflict, "CONFLICT", "a sandbox with this name exists")
			return
		}
	}
	image, ok := s.findImage(req.Image)
	if !ok {
		writeError(w, http.StatusNotFound, "IMAGE_NOT_FOUND", "no such image")
		return
	}
	for k, v := range req.Labels {
		if k == "" || len(v) > 512 {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "a label is not valid")
			return
		}
	}
	attached, ok := s.attachments(req.Secrets, nil)
	if !ok {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the secrets are not valid")
		return
	}
	sb := &sandbox{
		attached: attached,
		id:       newToken("sbx"), name: name, labels: copyLabels(req.Labels), image: image,
		cpu: valueOr(req.CPU, 1), memoryMiB: int64Or(req.MemoryMiB, 1024), diskMiB: int64Or(req.DiskMiB, 3072),
		created: s.now(), persistent: req.Persistent != nil && *req.Persistent, lifecycle: req.LifecyclePolicy,
		indexed: !s.stale,
	}
	sb.coresMax = valueOr(req.CoresMax, sb.cpu)
	s.sandboxes[sb.id] = sb
	s.order = append(s.order, sb.id)
	s.begin(sb, "create")
	s.creates++
	if key != "" {
		s.idem[key] = idempotent{id: sb.id, hash: hash}
	}
	writeJSON(w, http.StatusAccepted, s.operation(sb))
}

// operation renders the answer to an accepted create.
func (s *Server) operation(sb *sandbox) map[string]any {
	return map[string]any{
		"id": sb.id, "name": sb.name, "status": s.settle(sb), "wait_cap_seconds": 600,
		"toolbox_proxy_url": "http://127.0.0.1:1/toolbox/" + sb.id,
		"image":             map[string]any{"id": sb.image.ID, "name": sb.image.Name},
	}
}

// getSandbox handles GET /sandboxes/{id}.
func (s *Server) getSandbox(w http.ResponseWriter, id string) {
	if !s.allowed(w, ReadSandboxes) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.sandboxes[id]
	if !ok || s.settle(sb) == "deleted" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such sandbox")
		return
	}
	writeJSON(w, http.StatusOK, s.view(sb))
}

// act handles a lifecycle action or a delete.
func (s *Server) act(w http.ResponseWriter, id, action string) {
	permission := WriteSandboxes
	if action == "delete" {
		permission = DeleteSandboxes
	}
	if !s.allowed(w, permission) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sb, ok := s.sandboxes[id]
	if !ok || s.settle(sb) == "deleted" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "no such sandbox")
		return
	}
	status := s.settle(sb)
	needs := map[string]string{"start": "stopped", "stop": "running", "pause": "running", "resume": "paused"}
	switch {
	case status == "deleting":
		writeError(w, http.StatusConflict, "SANDBOX_TRANSITION_IN_PROGRESS", "the sandbox is being deleted")
		return
	case action != "delete" && len(sb.chain) > 0:
		writeError(w, http.StatusConflict, "SANDBOX_TRANSITION_IN_PROGRESS", "the sandbox is changing state")
		return
	case action != "delete" && status != needs[action]:
		writeError(w, http.StatusConflict, "CONFLICT", "the sandbox is "+status)
		return
	}
	s.begin(sb, action)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": sb.id, "status": s.settle(sb)})
}

// listSandboxes handles GET /sandboxes and GET /sandboxes/search.
func (s *Server) listSandboxes(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, ReadSandboxes) {
		return
	}
	query := r.URL.Query()
	limit := 50
	if text := query.Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 || n > 200 {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "limit must be 1 to 200")
			return
		}
		limit = n
	}
	var filter map[string]string
	if text := query.Get("labels"); text != "" {
		if err := json.Unmarshal([]byte(text), &filter); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_REQUEST", "labels must be a JSON object")
			return
		}
	}
	statuses := map[string]bool{}
	for _, value := range query["status"] {
		for _, status := range strings.Split(value, ",") {
			statuses[status] = true
		}
	}
	search := strings.HasSuffix(strings.TrimSuffix(r.URL.Path, "/"), "/search")
	after, err := decodeCursor(query.Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "BAD_REQUEST", "the cursor is not valid")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	matches := []*sandbox{}
	for _, id := range s.order {
		sb := s.sandboxes[id]
		status := s.settle(sb)
		switch {
		case status == "deleted", search && !sb.indexed, !containsAll(sb.labels, filter),
			len(statuses) > 0 && !statuses[status]:
			continue
		}
		matches = append(matches, sb)
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].id < matches[j].id })
	page := []map[string]any{}
	next := ""
	for _, sb := range matches {
		if after != "" && sb.id <= after {
			continue
		}
		if len(page) == limit {
			next = encodeCursor(page[len(page)-1]["id"].(string))
			break
		}
		item := s.view(sb)
		item["cursor"] = encodeCursor(sb.id)
		page = append(page, item)
	}
	body := map[string]any{"sandboxes": page}
	if next != "" {
		body["next_cursor"] = next
	}
	if search {
		body["total"], body["total_relation"] = len(matches), "eq"
	}
	writeJSON(w, http.StatusOK, body)
}

// Seed adds a sandbox that was not created through the API, as another
// installation or a person would. It starts running.
func (s *Server) Seed(name string, labels map[string]string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	sb := &sandbox{
		id: newToken("sbx"), name: name, labels: copyLabels(labels), image: s.images[0],
		cpu: 1, coresMax: 1, memoryMiB: 1024, diskMiB: 3072, created: s.now(), updated: s.now(),
		status: "running", indexed: true,
	}
	s.sandboxes[sb.id] = sb
	s.order = append(s.order, sb.id)
	return sb.id
}

// Remove deletes a sandbox out of band, as the Daytona console would.
func (s *Server) Remove(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sandboxes, id)
	s.order = slices.DeleteFunc(s.order, func(other string) bool { return other == id })
}

// SetStaleSearch makes search leave out sandboxes created from now on, until
// Reindex is called, as a lagging index does.
func (s *Server) SetStaleSearch(stale bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stale = stale
}

// Reindex makes every sandbox visible to search again.
func (s *Server) Reindex() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stale = false
	for _, sb := range s.sandboxes {
		sb.indexed = true
	}
}

// SandboxInfo describes a sandbox for a test to inspect.
type SandboxInfo struct {
	ID     string
	Name   string
	Status string
	Labels map[string]string
	CPU    float64
	Memory int64
	Disk   int64
}

// Sandboxes returns the sandboxes that exist, oldest first.
func (s *Server) Sandboxes() []SandboxInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SandboxInfo{}
	for _, id := range s.order {
		sb, ok := s.sandboxes[id]
		if !ok {
			continue
		}
		status := s.settle(sb)
		if status == "deleted" {
			continue
		}
		out = append(out, SandboxInfo{ID: sb.id, Name: sb.name, Status: status, Labels: copyLabels(sb.labels), CPU: sb.cpu, Memory: sb.memoryMiB, Disk: sb.diskMiB})
	}
	return out
}

// Creates returns how many creates the server accepted. A replayed create
// does not count.
func (s *Server) Creates() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.creates
}

// hashOf fingerprints a create body without its idempotency key, so a retry
// that moves the key between header and body still matches.
func hashOf(body []byte) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) == nil {
		delete(fields, "idempotency_key")
		body, _ = json.Marshal(fields)
	}
	sum := sha256.Sum256(body)
	return fmt.Sprintf("%x", sum)
}

// hasReservedPrefix reports whether name starts with a prefix Daytona keeps.
func hasReservedPrefix(name string) bool {
	for _, prefix := range reservedPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// containsAll reports whether labels hold every pair of filter.
func containsAll(labels, filter map[string]string) bool {
	for key, value := range filter {
		if got, ok := labels[key]; !ok || got != value {
			return false
		}
	}
	return true
}

// copyLabels returns a copy of labels, never nil.
func copyLabels(labels map[string]string) map[string]string {
	out := make(map[string]string, len(labels))
	for key, value := range labels {
		out[key] = value
	}
	return out
}

// valueOr returns *p, or fallback when p is nil.
func valueOr(p *float64, fallback float64) float64 {
	if p == nil {
		return fallback
	}
	return *p
}

// int64Or returns *p, or fallback when p is nil.
func int64Or(p *int64, fallback int64) int64 {
	if p == nil {
		return fallback
	}
	return *p
}

// encodeCursor makes an opaque cursor that continues after id.
func encodeCursor(id string) string { return base64.RawURLEncoding.EncodeToString([]byte(id)) }

// decodeCursor reads a cursor made by encodeCursor.
func decodeCursor(text string) (string, error) {
	if text == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || !strings.HasPrefix(string(raw), "sbx_") {
		return "", fmt.Errorf("bad cursor")
	}
	return string(raw), nil
}
