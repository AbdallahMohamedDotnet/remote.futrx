// Package transport is the Daytona module's HTTP API. It works out who is
// calling and reads the request; the service decides what the caller may do.
package transport

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona/service"
)

// Handler serves the Daytona routes.
type Handler struct {
	service *service.Service
}

// imagesResponse is the body of the image list.
type imagesResponse struct {
	Images []daytona.Image `json:"images"`
}

// New returns a Handler for svc.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the Daytona routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	sandbox := daytona.SandboxesRoute + "/{" + daytona.SandboxIDWildcard + "}"
	mux.HandleFunc("GET "+daytona.ChatOptionsRoute, h.chatOptions)
	mux.HandleFunc("GET "+daytona.StatusRoute, h.status)
	mux.HandleFunc("GET "+daytona.ConnectionRoute, h.getConnection)
	mux.HandleFunc("PUT "+daytona.ConnectionRoute, h.putConnection)
	mux.HandleFunc("DELETE "+daytona.ConnectionRoute, h.deleteConnection)
	mux.HandleFunc("POST "+daytona.ConnectionTestRoute, h.testConnection)
	mux.HandleFunc("GET "+daytona.LimitsRoute, h.getLimits)
	mux.HandleFunc("PUT "+daytona.LimitsRoute, h.putLimits)
	mux.HandleFunc("PUT "+daytona.ModelKeysRoute+"/{"+daytona.ProviderWildcard+"}", h.putModelKey)
	mux.HandleFunc("DELETE "+daytona.ModelKeysRoute+"/{"+daytona.ProviderWildcard+"}", h.deleteModelKey)
	mux.HandleFunc("POST "+daytona.HostKeyConfirmRoute, h.confirmHostKey)
	mux.HandleFunc("GET "+daytona.ImagesRoute, h.images)
	mux.HandleFunc("GET "+daytona.UsageRoute, h.usage)
	mux.HandleFunc("GET "+daytona.SandboxesRoute, h.list)
	mux.HandleFunc("POST "+daytona.SandboxesRoute, h.create)
	mux.HandleFunc("GET "+sandbox, h.get)
	registerWorkspace(mux, sandbox, h.service)
	mux.HandleFunc("DELETE "+sandbox, h.delete)
	mux.HandleFunc("POST "+sandbox+"/start", h.lifecycle(daytona.ActionStart))
	mux.HandleFunc("POST "+sandbox+"/stop", h.lifecycle(daytona.ActionStop))
	mux.HandleFunc("POST "+sandbox+"/pause", h.lifecycle(daytona.ActionPause))
	mux.HandleFunc("POST "+sandbox+"/resume", h.lifecycle(daytona.ActionResume))
}

// status answers any signed-in caller.
func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	status, err := h.service.Status(r.Context(), caller)
	reply(w, http.StatusOK, status, err)
}

// getConnection describes the connection.
func (h *Handler) getConnection(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	info, err := h.service.Connection(r.Context(), caller)
	reply(w, http.StatusOK, info, err)
}

// putConnection verifies and saves a connection.
func (h *Handler) putConnection(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var update daytona.ConnectionUpdate
	if !decode(w, r, &update) {
		return
	}
	info, err := h.service.SaveConnection(r.Context(), caller, update)
	reply(w, http.StatusOK, info, err)
}

// deleteConnection forgets the connection.
func (h *Handler) deleteConnection(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	result, err := h.service.DeleteConnection(r.Context(), caller)
	reply(w, http.StatusOK, result, err)
}

// testConnection checks the saved connection against Daytona.
func (h *Handler) testConnection(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	result, err := h.service.TestConnection(r.Context(), caller)
	reply(w, http.StatusOK, result, err)
}

// putModelKey gives Daytona a provider's model key.
func (h *Handler) putModelKey(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var update daytona.ModelKeyUpdate
	if !decode(w, r, &update) {
		return
	}
	info, err := h.service.SetModelKey(r.Context(), caller, r.PathValue(daytona.ProviderWildcard), update)
	reply(w, http.StatusOK, info, err)
}

// deleteModelKey removes a provider's model key from Daytona.
func (h *Handler) deleteModelKey(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	noContent(w, h.service.DeleteModelKey(r.Context(), caller, r.PathValue(daytona.ProviderWildcard)))
}

// confirmHostKey confirms the SSH host key of a gateway.
func (h *Handler) confirmHostKey(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var request daytona.HostKeyConfirmation
	if !decode(w, r, &request) {
		return
	}
	info, err := h.service.ConfirmHostKey(r.Context(), caller, request)
	reply(w, http.StatusOK, info, err)
}

// getLimits returns the limits.
func (h *Handler) getLimits(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	limits, err := h.service.Limits(r.Context(), caller)
	reply(w, http.StatusOK, limits, err)
}

// putLimits replaces the limits.
func (h *Handler) putLimits(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var limits daytona.Limits
	if !decode(w, r, &limits) {
		return
	}
	saved, err := h.service.SetLimits(r.Context(), caller, limits)
	reply(w, http.StatusOK, saved, err)
}

// images lists the images the caller may use.
func (h *Handler) images(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	images, err := h.service.Images(r.Context(), caller)
	if images == nil {
		images = []daytona.Image{}
	}
	reply(w, http.StatusOK, imagesResponse{Images: images}, err)
}

// usage reports spending and sandbox counts.
func (h *Handler) usage(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	usage, err := h.service.Usage(r.Context(), caller)
	reply(w, http.StatusOK, usage, err)
}

// list returns a page of sandboxes.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	scope := query.Get("scope")
	if scope == "" {
		scope = daytona.ScopeMine
	}
	limit := 0
	if text := query.Get("limit"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid request: limit must be a positive number")
			return
		}
		limit = parsed
	}
	page, err := h.service.List(r.Context(), caller, scope, query.Get("cursor"), limit)
	reply(w, http.StatusOK, page, err)
}

// create makes a sandbox.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	var input daytona.CreateInput
	if !decode(w, r, &input) {
		return
	}
	sandbox, err := h.service.Create(r.Context(), caller, input, r.Header.Get(daytona.IdempotencyKeyHeader))
	reply(w, http.StatusCreated, sandbox, err)
}

// get returns one sandbox.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	sandbox, err := h.service.Get(r.Context(), caller, r.PathValue(daytona.SandboxIDWildcard))
	reply(w, http.StatusOK, sandbox, err)
}

// delete deletes a sandbox.
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	noContent(w, h.service.Delete(r.Context(), caller, r.PathValue(daytona.SandboxIDWildcard)))
}

// lifecycle returns the handler of one lifecycle action.
func (h *Handler) lifecycle(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		caller, ok := coretransport.RequireCaller(w, r)
		if !ok {
			return
		}
		id := r.PathValue(daytona.SandboxIDWildcard)
		var sandbox daytona.Sandbox
		var err error
		switch action {
		case daytona.ActionStart:
			sandbox, err = h.service.Start(r.Context(), caller, id)
		case daytona.ActionStop:
			sandbox, err = h.service.Stop(r.Context(), caller, id)
		case daytona.ActionPause:
			sandbox, err = h.service.Pause(r.Context(), caller, id)
		default:
			sandbox, err = h.service.Resume(r.Context(), caller, id)
		}
		reply(w, http.StatusOK, sandbox, err)
	}
}

// decode reads a request body that must be one JSON object of known fields,
// at most MaxRequestBytes long, with nothing after it. It answers 400 itself.
func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	return decodeBounded(w, r, into, daytona.MaxRequestBytes)
}

// decodeBounded applies the same JSON rules to larger editor payloads.
func decodeBounded(w http.ResponseWriter, r *http.Request, into any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
		return false
	}
	return true
}

// reply writes body, or the error if there is one. Reads are never cached.
func reply(w http.ResponseWriter, status int, body any, err error) {
	if err != nil {
		sendError(w, err)
		return
	}
	if status == http.StatusOK {
		w.Header().Set("Cache-Control", "no-store")
	}
	coretransport.SendJSON(w, status, body)
}

// noContent answers 204, or the error if there is one.
func noContent(w http.ResponseWriter, err error) {
	if err != nil {
		sendError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sendError answers with the status of one of the module's errors and its
// text, which never holds a secret. Any other error is logged and answered
// as a plain failure. What reaches it comes from the module's own stores and
// holds no key.
func sendError(w http.ResponseWriter, err error) {
	statuses := []struct {
		kind   error
		status int
	}{
		{daytona.ErrNotConfigured, http.StatusServiceUnavailable},
		{daytona.ErrDisabled, http.StatusServiceUnavailable},
		{daytona.ErrForbidden, http.StatusForbidden},
		{daytona.ErrForeign, http.StatusForbidden},
		{daytona.ErrNotFound, http.StatusNotFound},
		{daytona.ErrInvalid, http.StatusBadRequest},
		{daytona.ErrRemoteRejected, http.StatusBadRequest},
		{daytona.ErrState, http.StatusConflict},
		{daytona.ErrUserLimit, http.StatusConflict},
		{daytona.ErrTotalLimit, http.StatusConflict},
		{daytona.ErrSizeLimit, http.StatusConflict},
		{daytona.ErrIdempotencyConflict, http.StatusConflict},
		{daytona.ErrCreateInProgress, http.StatusConflict},
		{daytona.ErrRemoteConflict, http.StatusConflict},
		{daytona.ErrHostKeyMismatch, http.StatusConflict},
		{daytona.ErrModelKeyInUse, http.StatusConflict},
		{daytona.ErrSecretNameTaken, http.StatusConflict},
		{daytona.ErrRemoteStale, http.StatusConflict},
		{daytona.ErrHostUnreachable, http.StatusBadGateway},
		{daytona.ErrCreateUncertain, http.StatusBadGateway},
		{daytona.ErrDaytonaCredentials, http.StatusBadGateway},
		{daytona.ErrRemoteBudget, http.StatusBadGateway},
		{daytona.ErrRemoteRateLimit, http.StatusBadGateway},
		{daytona.ErrRemoteUnavailable, http.StatusBadGateway},
		{daytona.ErrRemoteUncertain, http.StatusBadGateway},
	}
	for _, known := range statuses {
		if errors.Is(err, known.kind) {
			coretransport.SendErr(w, known.status, err.Error())
			return
		}
	}
	slog.Error("daytona request failed", "error", err.Error())
	coretransport.SendErr(w, http.StatusInternalServerError, "internal error")
}

// chatOptions previews the selected project and available shared keys.
func (h *Handler) chatOptions(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	options, err := h.service.ChatOptions(r.Context(), caller, r.URL.Query().Get("projectId"))
	reply(w, http.StatusOK, options, err)
}
