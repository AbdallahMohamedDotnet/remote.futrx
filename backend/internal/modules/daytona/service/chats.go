package service

import (
	"context"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// ChatPlan is the secret-free response from the installed provider.
type ChatPlan struct {
	Providers []string `json:"providers"`
	CPU       float64  `json:"cpu"`
	Memory    int      `json:"memoryGiB"`
	Disk      int      `json:"diskGiB"`
}

// ChatSources supplies project membership, repository inspection and the
// model provider of each installed harness at server composition.
type ChatSources struct {
	Installed func(context.Context, string) bool
	Plan      func(context.Context, coreaccess.Caller, string, string, daytona.Limits) (ChatPlan, error)
	Member    func(context.Context, project.ID, string) (bool, error)
	Admin     func(context.Context, string) (bool, error)
	Inspect   func(context.Context, string) (daytona.Repository, error)
	Provider  func(string) string
}

// chatPolicy checks project and provider access at creation and turn time.
type chatPolicy struct{ *Service }

// checkChat checks actor identity, membership, permission and connection in order.
func (s chatPolicy) checkChat(ctx context.Context, caller coreaccess.Caller, id string) (daytona.Connection, daytona.State, error) {
	var empty daytona.State
	var none daytona.Connection
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || actor.IsSystem() || !project.ValidID(project.ID(id)) || s.chatSources.Admin == nil {
		return none, empty, daytona.ErrForbidden
	}
	ident, err := s.access.identify(ctx, caller)
	if err != nil || !ident.registered {
		return none, empty, daytona.ErrForbidden
	}
	admin, err := s.chatSources.Admin(ctx, ident.email)
	if err != nil {
		return none, empty, err
	}
	if !admin {
		member, err := s.chatSources.Member(ctx, project.ID(id), ident.email)
		if err != nil || !member {
			return none, empty, daytona.ErrNotFound
		}
	}
	if err := s.creator.authorize(ctx, ident, id); err != nil {
		return none, empty, err
	}
	if s.chatSources.Installed == nil || !s.chatSources.Installed(ctx, id) {
		return none, empty, daytona.ErrDisabled
	}
	conn, set, err := s.store.Connection(ctx)
	if err != nil {
		return none, empty, err
	}
	if !set {
		return none, empty, daytona.ErrNotConfigured
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return none, empty, err
	}
	if !state.Limits.Enabled {
		return none, empty, daytona.ErrDisabled
	}
	return conn, state, nil
}

// chatKey finds the usable secret in the connected project.
func (s chatPolicy) chatKey(conn daytona.Connection, state daytona.State, provider string) (daytona.ModelKey, error) {
	name := s.chatSources.Provider(provider)
	for _, key := range state.ModelKeys {
		if key.DaytonaProjectID == conn.ProjectID && key.Provider == name && name != "" && !key.Unconfirmed {
			return key, nil
		}
	}
	return daytona.ModelKey{}, fmt.Errorf("%w: this agent needs a shared model key in Daytona settings", daytona.ErrInvalid)
}

// gateway requires a confirmed fingerprint for the configured gateway.
func (s chatPolicy) gateway(ctx context.Context, conn daytona.Connection, state daytona.State) error {
	host, port, err := s.remote.SSHGateway(ctx, conn)
	if err != nil {
		return err
	}
	key, ok := state.HostKey(conn.APIURL, host, port)
	if !ok || key.Status() != daytona.HostKeyConfirmed {
		return daytona.ErrHostKeyMismatch
	}
	return nil
}

// profile refuses a run when the application backend is unavailable.
func (s chatPolicy) profile(ctx context.Context, caller coreaccess.Caller, projectID, provider string, limits daytona.Limits) (ChatPlan, error) {
	if s.chatSources.Plan == nil {
		return ChatPlan{}, daytona.ErrDisabled
	}
	return s.chatSources.Plan(ctx, caller, projectID, provider, limits)
}

// ChatOptions reveals repository details only to authorized project members.
func (s chatPolicy) ChatOptions(ctx context.Context, caller coreaccess.Caller, id string) (daytona.ChatOptions, error) {
	out := daytona.ChatOptions{Providers: []daytona.ChatProvider{}}
	conn, state, err := s.checkChat(ctx, caller, id)
	switch err {
	case nil:
	case daytona.ErrForbidden, daytona.ErrDisabled, daytona.ErrNotConfigured:
		out.Reason = err.Error()
		return out, nil
	default:
		return out, err
	}
	out.SendsProjectSecrets = state.Limits.SendProjectSecrets
	plan, err := s.profile(ctx, caller, id, "", state.Limits)
	if err != nil {
		return out, err
	}
	for _, id := range plan.Providers {
		p := daytona.ChatProvider{ID: id}
		if _, err := s.chatKey(conn, state, id); err != nil {
			p.Reason = err.Error()
		} else {
			p.Available = true
			out.Available = true
		}
		out.Providers = append(out.Providers, p)
	}
	if err := s.gateway(ctx, conn, state); err != nil {
		out.Available = false
		out.Reason = "Ask an administrator to check the Daytona SSH gateway and confirm its fingerprint."
	} else if !out.Available {
		out.Reason = "Ask an administrator to add a shared model key."
	}
	out.Repository, err = s.chatSources.Inspect(ctx, id)
	return out, err
}

// AuthorizeChat captures the pushed revision before the first turn.
func (s chatPolicy) AuthorizeChat(ctx context.Context, caller coreaccess.Caller, id, provider string) (daytona.Repository, error) {
	var empty daytona.Repository
	conn, state, err := s.checkChat(ctx, caller, id)
	if err != nil {
		return empty, err
	}
	if _, err = s.chatKey(conn, state, provider); err != nil {
		return empty, err
	}
	if err = s.gateway(ctx, conn, state); err != nil {
		return empty, err
	}
	if _, err = s.profile(ctx, caller, id, provider, state.Limits); err != nil {
		return empty, err
	}
	repo, err := s.chatSources.Inspect(ctx, id)
	if err != nil {
		return empty, err
	}
	if repo.Problem != "" || repo.Commit == "" || repo.Origin == "" {
		return empty, fmt.Errorf("%w: %s", daytona.ErrInvalid, repo.Problem)
	}
	return repo, nil
}
