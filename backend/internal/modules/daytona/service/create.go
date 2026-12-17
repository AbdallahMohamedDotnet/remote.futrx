package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// creator carries out creates: it validates a request, reserves room in the
// ledger, asks Daytona for the sandbox, and recovers when the answer is lost.
type creator struct {
	store      Store
	remote     Remote
	projects   Projects
	access     access
	ledger     ledger
	flights    *flights
	reconciler *reconciler
}

// create implements Service.Create. The ledger reserves room under the limits
// before Daytona is called, so concurrent creates cannot exceed them. The
// Daytona call outlives the request. When its answer is lost the sandbox is
// looked for by label and the same request is sent once more under the same
// key; if that is not settled either, the reservation stays and
// ErrCreateUncertain says so.
func (c creator) create(ctx context.Context, caller coreaccess.Caller, input daytona.CreateInput, key string) (daytona.Sandbox, error) {
	ident, err := c.access.identify(ctx, caller)
	if err != nil {
		return daytona.Sandbox{}, err
	}
	input.Name, input.Image, input.ProjectID = strings.TrimSpace(input.Name), strings.TrimSpace(input.Image), strings.TrimSpace(input.ProjectID)
	if err := c.authorize(ctx, ident, input.ProjectID); err != nil {
		return daytona.Sandbox{}, err
	}
	conn, configured, err := c.store.Connection(ctx)
	if err != nil {
		return daytona.Sandbox{}, err
	}
	if !configured {
		return daytona.Sandbox{}, daytona.ErrNotConfigured
	}
	state, err := c.store.State(ctx)
	if err != nil {
		return daytona.Sandbox{}, err
	}
	if !state.Limits.Enabled {
		return daytona.Sandbox{}, daytona.ErrDisabled
	}
	if key == "" {
		key = newID()
	} else if !daytona.ValidIdempotencyKey(key) {
		return daytona.Sandbox{}, fmt.Errorf("%w: the Idempotency-Key must be 1 to %d printable characters", daytona.ErrInvalid, daytona.MaxIdempotencyKeyLength)
	}
	spec, err := c.spec(ctx, conn, state.Limits, input)
	if err != nil {
		return daytona.Sandbox{}, err
	}
	v := viewer{ident: ident, key: conn.APIKey, state: state}
	for attempt := 0; attempt < 3; attempt++ {
		sandbox, retry, err := c.once(ctx, conn, v, input, spec, key, attempt == 0)
		if !retry {
			return sandbox, err
		}
	}
	return daytona.Sandbox{}, daytona.ErrCreateUncertain
}

// authorize checks that the caller may create a sandbox, for a project's
// chats or not, and that the project exists.
func (c creator) authorize(ctx context.Context, ident identity, projectID string) error {
	var ok bool
	var err error
	if projectID == "" {
		ok, err = c.access.platform(ctx, daytona.PermissionSandboxesCreate)
	} else {
		if !project.ValidID(project.ID(projectID)) {
			return fmt.Errorf("%w: the project does not exist", daytona.ErrInvalid)
		}
		ok, err = c.access.allowed(ctx, daytona.PermissionChatsRun, coreaccess.ProjectScope(projectID))
	}
	if err != nil {
		return err
	}
	if !ok || !ident.registered {
		return daytona.ErrForbidden
	}
	if projectID != "" {
		if _, err := c.projects.Get(ctx, project.ID(projectID)); errors.Is(err, project.ErrNotFound) || errors.Is(err, project.ErrInvalidID) {
			return fmt.Errorf("%w: the project does not exist", daytona.ErrInvalid)
		} else if err != nil {
			return err
		}
	}
	return nil
}

// spec validates the request against the limits and resolves what Daytona
// will be asked for.
func (c creator) spec(ctx context.Context, conn daytona.Connection, limits daytona.Limits, input daytona.CreateInput) (daytona.Spec, error) {
	switch {
	case !daytona.ValidName(input.Name):
		return daytona.Spec{}, fmt.Errorf("%w: the name must be 1 to %d letters, digits, periods, underscores, or hyphens, and may not start with a period or a name Daytona reserves", daytona.ErrInvalid, daytona.MaxNameLength)
	case !daytona.ValidCPU(input.CPU):
		return daytona.Spec{}, fmt.Errorf("%w: cpu must be a positive multiple of %v", daytona.ErrInvalid, daytona.CPUStep)
	case input.MemoryGiB < 1 || input.DiskGiB < 1 || input.IdleMinutes < 0:
		return daytona.Spec{}, fmt.Errorf("%w: memoryGiB and diskGiB must be whole numbers of at least 1, and idleMinutes may not be negative", daytona.ErrInvalid)
	case input.Image != "" && !daytona.ValidRef(input.Image):
		return daytona.Spec{}, fmt.Errorf("%w: the image is not valid", daytona.ErrInvalid)
	}
	if err := limits.CheckSize(input.CPU, input.MemoryGiB, input.DiskGiB); err != nil {
		return daytona.Spec{}, err
	}
	idle := input.IdleMinutes
	if idle == 0 {
		idle = limits.IdleMinutes
	}
	if idle > limits.IdleMinutes {
		return daytona.Spec{}, fmt.Errorf("%w: idleMinutes exceeds the limit of %d", daytona.ErrSizeLimit, limits.IdleMinutes)
	}
	image, err := c.image(ctx, conn, limits, input.Image)
	if err != nil {
		return daytona.Spec{}, err
	}
	return daytona.Spec{
		Image: image, CPU: input.CPU, MemoryGiB: input.MemoryGiB, DiskGiB: input.DiskGiB,
		IdleMinutes: idle, Network: limits.Clone().Network,
	}, nil
}

// image returns the image to create from. When limits name allowed images,
// the image is required, looked up in Daytona, and must be allowed and ready;
// the sandbox is then created from its ID, so a renamed image cannot be
// swapped in.
func (c creator) image(ctx context.Context, conn daytona.Connection, limits daytona.Limits, ref string) (string, error) {
	if len(limits.AllowedImages) == 0 {
		return ref, nil
	}
	if ref == "" {
		return "", fmt.Errorf("%w: an image is required", daytona.ErrInvalid)
	}
	image, err := c.remote.Image(ctx, conn, ref)
	if errors.Is(err, daytona.ErrNotFound) {
		return "", fmt.Errorf("%w: the image does not exist", daytona.ErrInvalid)
	}
	if err != nil {
		return "", err
	}
	if !limits.AllowsImage(image.ID, image.Name) {
		return "", fmt.Errorf("%w: the image is not on the allowed list", daytona.ErrInvalid)
	}
	if image.Status != daytona.ImageReady {
		return "", fmt.Errorf("%w: the image is not ready", daytona.ErrInvalid)
	}
	return image.ID, nil
}

// once makes one attempt to answer a create: reserve room, or find the
// earlier request with the same key, and carry it out. retry is true when
// the earlier sandbox was gone from Daytona and the request should start over.
// A limit refusal is retried once after reconciling, in case records of
// sandboxes deleted in Daytona are holding room.
func (c creator) once(ctx context.Context, conn daytona.Connection, v viewer, input daytona.CreateInput, spec daytona.Spec, key string, mayReconcile bool) (sandbox daytona.Sandbox, retry bool, err error) {
	id := newID()
	c.flights.claim(id)
	defer c.flights.release(id)

	got, err := c.ledger.reserve(ctx, conn, v.ident, input, spec, key, id)
	if mayReconcile && (errors.Is(err, daytona.ErrUserLimit) || errors.Is(err, daytona.ErrTotalLimit)) {
		_ = c.reconciler.onDemand(ctx, conn)
		got, err = c.ledger.reserve(ctx, conn, v.ident, input, spec, key, id)
	}
	if err != nil {
		return daytona.Sandbox{}, false, err
	}
	if got.existing {
		return c.replay(ctx, conn, v, got.record)
	}
	sandbox, err = c.provision(ctx, conn, v, got.record, true)
	return sandbox, false, err
}

// replay answers a request whose key is already in the ledger. A sandbox that
// was bound is read live; one that is gone starts the request over. A
// reservation that never got an answer is carried out again, unless it is
// still running here.
func (c creator) replay(ctx context.Context, conn daytona.Connection, v viewer, record daytona.Record) (daytona.Sandbox, bool, error) {
	if record.DaytonaID == "" {
		if !c.flights.claim(record.ID) {
			return daytona.Sandbox{}, false, daytona.ErrCreateInProgress
		}
		defer c.flights.release(record.ID)
		// The create may have finished between reading the record and now.
		current, ok, err := c.ledger.current(ctx, record.ID)
		if err != nil {
			return daytona.Sandbox{}, false, err
		}
		if !ok {
			return daytona.Sandbox{}, false, daytona.ErrCreateUncertain
		}
		record = current
		if record.DaytonaID == "" {
			sandbox, err := c.provision(ctx, conn, v, record, false)
			return sandbox, false, err
		}
	}
	remote, err := c.remote.Get(ctx, conn, record.DaytonaID)
	if errors.Is(err, daytona.ErrNotFound) || (err == nil && remote.State == daytona.StateDestroyed) {
		c.ledger.drop(ctx, &record)
		return daytona.Sandbox{}, true, nil
	}
	if err != nil {
		return daytona.Sandbox{}, false, err
	}
	return present(v, true, &record, remote), false, nil
}

// provision asks Daytona to create the sandbox a reservation stands for, and
// binds the answer to the record. The caller holds the reservation's claim.
// The call is made on a context detached from the request, so a browser that
// goes away does not leave a sandbox Remote does not know about.
//
// first says this is the first create ever sent for the reservation. Only
// then does a refusal prove that no sandbox exists, so only then is the
// reservation released. A refusal of any later attempt says nothing about the
// earlier ones, whose answers were lost: the reservation stays, for the
// retry or the reconcile to settle.
func (c creator) provision(ctx context.Context, conn daytona.Connection, v viewer, record daytona.Record, first bool) (daytona.Sandbox, error) {
	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), daytona.CreateTimeout)
	defer cancel()
	request := remoteCreate(v.state, record)
	created, err := c.remote.Create(detached, conn, request)
	if err != nil {
		if !daytona.Uncertain(err) {
			if !first {
				return daytona.Sandbox{}, daytona.ErrCreateUncertain
			}
			return daytona.Sandbox{}, c.refuse(detached, record, err)
		}
		var found bool
		if created, found = c.findByRequest(detached, conn, v.state.InstanceID, record.ID); !found {
			if created, err = c.remote.Create(detached, conn, request); err != nil {
				return daytona.Sandbox{}, daytona.ErrCreateUncertain
			}
		}
	}
	if err := c.ledger.bind(detached, record.ID, created.ID); err != nil {
		return daytona.Sandbox{}, fmt.Errorf("record sandbox: %w", err)
	}
	record.DaytonaID = created.ID
	remote, err := c.remote.Get(detached, conn, created.ID)
	if err != nil {
		remote = created
		remote.Labels = request.Labels
	}
	return present(v, true, &record, remote), nil
}

// refuse releases a reservation Daytona refused, and returns the error to
// show. A missing image is the caller's mistake.
func (c creator) refuse(ctx context.Context, record daytona.Record, err error) error {
	c.ledger.release(ctx, record.ID)
	if errors.Is(err, daytona.ErrNotFound) {
		return fmt.Errorf("%w: the image does not exist", daytona.ErrInvalid)
	}
	return err
}

// findByRequest looks for the sandbox a reservation created, by its request
// label.
func (c creator) findByRequest(ctx context.Context, conn daytona.Connection, instanceID, requestID string) (daytona.RemoteSandbox, bool) {
	page, err := c.remote.Search(ctx, conn, daytona.RemoteSearch{
		Labels: map[string]string{daytona.LabelInstance: instanceID, daytona.LabelRequest: requestID},
		Limit:  10,
	})
	if err != nil {
		return daytona.RemoteSandbox{}, false
	}
	for _, remote := range page.Sandboxes {
		if remote.State != daytona.StateDestroyed {
			return remote, true
		}
	}
	return daytona.RemoteSandbox{}, false
}

// remoteCreate builds the request to Daytona for a reservation. Its
// idempotency key is the record's ID, so every attempt is the same request.
func remoteCreate(state daytona.State, record daytona.Record) daytona.RemoteCreate {
	labels := map[string]string{
		daytona.LabelInstance: state.InstanceID,
		daytona.LabelRequest:  record.ID,
	}
	if record.OwnerEmail != "" {
		labels[daytona.LabelOwner] = state.OwnerLabel(record.OwnerEmail, record.OwnerRegisteredAt)
	}
	if record.ChatID != "" {
		labels[daytona.LabelChat] = record.ChatID
	}
	if record.ProjectID != "" {
		labels[daytona.LabelProject] = record.ProjectID
	}
	return daytona.RemoteCreate{
		Key: record.ID, Name: record.Name, Image: record.Spec.Image,
		CPU: record.Spec.CPU, MemoryGiB: record.Spec.MemoryGiB, DiskGiB: record.Spec.DiskGiB,
		IdleMinutes: record.Spec.IdleMinutes, Labels: labels, Network: record.Spec.Network,
	}
}
