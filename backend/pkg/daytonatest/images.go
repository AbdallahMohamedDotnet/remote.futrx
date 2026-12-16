package daytonatest

import (
	"net/http"
	"strings"
)

// permissionNames is the full list, as the key reports it.
func (s *Server) permissionNames() []string {
	names := []string{}
	for _, name := range []string{ReadSandboxes, WriteSandboxes, DeleteSandboxes, ReadImages, ReadSpending, ReadSecrets, WriteSecrets, DeleteSecrets} {
		if s.perms[name] {
			names = append(names, name)
		}
	}
	return names
}

// currentKey handles GET /api-keys/current.
func (s *Server) currentKey(w http.ResponseWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"id": "0b6f2c1e-5a1d-4a6f-8f55-7d3f6a9c1e22", "project_id": s.opts.ProjectID, "name": "fake key",
		"created_at": timestamp(s.now()), "project_permissions": s.permissionNames(), "sync_to_v0": false,
		"key_prefix": "dtn_fa", "key_suffix": "ests",
		"context": map[string]any{
			"project_name": s.opts.ProjectName, "org_id": "9c1e0a52-77b3-4c3e-bb0e-2a6d5f4e8c01", "org_name": "fake-org",
		},
	})
}

// usageBudget handles GET /usage/budget.
func (s *Server) usageBudget(w http.ResponseWriter) {
	if !s.allowed(w, ReadSpending) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := timestamp(s.now())
	body := map[string]any{
		"monthly_limit_cents": nil, "period_start_date": now[:8] + "01", "created_at": now, "updated_at": now,
	}
	if s.budget != nil {
		body["monthly_limit_cents"], body["spent_cents"] = s.budget.MonthlyLimitCents, s.budget.SpentCents
	}
	writeJSON(w, http.StatusOK, body)
}

// imageItem renders an image in the contract's shape.
func (s *Server) imageItem(image Image) map[string]any {
	status := image.Status
	if status == "" {
		status = "ready"
	}
	now := timestamp(s.now())
	return map[string]any{
		"id": image.ID, "name": image.Name, "status": status, "default": image.Default, "platform": image.Default,
		"anonymous": false, "class": "linux", "created_at": now, "updated_at": now, "origin": "platform",
		"region_id": "us", "region_ids": []string{"us"}, "retention": "permanent", "format_version": 2,
		"format_outdated": false, "deprecated": false, "cursor": image.ID,
	}
}

// listImages handles GET /images and GET /images/search.
func (s *Server) listImages(w http.ResponseWriter, r *http.Request) {
	if !s.allowed(w, ReadImages) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []map[string]any{}
	for _, image := range s.images {
		items = append(items, s.imageItem(image))
	}
	body := map[string]any{"images": items}
	if strings.HasSuffix(r.URL.Path, "/search") {
		body["total"], body["total_relation"] = len(items), "eq"
	}
	writeJSON(w, http.StatusOK, body)
}

// getImage handles GET /images/{id}. The id may also be a name.
func (s *Server) getImage(w http.ResponseWriter, ref string) {
	if !s.allowed(w, ReadImages) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, image := range s.images {
		if image.ID == ref || image.Name == ref {
			item := s.imageItem(image)
			delete(item, "cursor")
			writeJSON(w, http.StatusOK, item)
			return
		}
	}
	writeError(w, http.StatusNotFound, "IMAGE_NOT_FOUND", "no such image")
}

// findImage resolves an image reference from a create. A nil or empty
// reference is the default image. The caller holds the lock.
func (s *Server) findImage(ref *string) (Image, bool) {
	for _, image := range s.images {
		if ref == nil || *ref == "" {
			if image.Default {
				return image, true
			}
			continue
		}
		if image.ID == *ref || image.Name == *ref {
			return image, true
		}
	}
	if ref == nil || *ref == "" {
		return s.images[0], true
	}
	return Image{}, false
}
