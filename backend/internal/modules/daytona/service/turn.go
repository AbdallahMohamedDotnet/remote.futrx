package service

import (
	"context"
	"fmt"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// AgentInstaller prepares a pinned CLI and its repository inside one sandbox.
type AgentInstaller interface {
	PrepareAgent(context.Context, daytona.Connection, string, daytona.AgentSetup) (daytona.AgentTarget, error)
}

// Turn contains only server-selected values, never a browser-supplied target.
type Turn struct {
	ProjectID, ChatID, SandboxID string
	Setup                        daytona.AgentSetup
	Bind                         func(context.Context, string) error
	Report                       func(step, id string)
}

// turnSetup prepares a chat in an authorized project.
type turnSetup struct{ chatPolicy }

// report publishes a setup step without remote command output.
func (t Turn) report(step string) {
	if t.Report != nil {
		t.Report(step, t.SandboxID)
	}
}

// PrepareTurn checks the prompting user again on every turn. Once a chat
// has a binding, a missing machine is an error, never a new checkout.
func (s turnSetup) PrepareTurn(ctx context.Context, t Turn) (daytona.AgentTarget, error) {
	var zero daytona.AgentTarget
	actor, ok := coreaccess.ActorFromContext(ctx)
	installer, supported := s.remote.(AgentInstaller)
	if !ok || actor.IsSystem() || !supported || t.ChatID == "" || t.Bind == nil {
		return zero, daytona.ErrForbidden
	}
	caller := coreaccess.Caller{Email: actor.Email}
	conn, state, err := s.checkChat(ctx, caller, t.ProjectID)
	if err != nil {
		return zero, err
	}
	key, err := s.chatKey(conn, state, t.Setup.Provider)
	if err != nil {
		return zero, err
	}
	if err = s.gateway(ctx, conn, state); err != nil {
		return zero, err
	}
	plan, err := s.profile(ctx, caller, t.ProjectID, t.Setup.Provider, state.Limits)
	if err != nil {
		return zero, err
	}
	fresh := t.SandboxID == ""
	if fresh {
		limits := state.Limits
		input := daytona.CreateInput{Name: "chat-" + t.ChatID, CPU: plan.CPU, MemoryGiB: plan.Memory, DiskGiB: plan.Disk, ProjectID: t.ProjectID, ChatID: t.ChatID}
		if len(limits.AllowedImages) > 0 {
			input.Image = limits.AllowedImages[0]
		}
		t.report("creating")
		box, err := s.Create(ctx, caller, input, "chat-"+t.ChatID)
		if err != nil {
			return zero, err
		}
		t.SandboxID = box.ID
		if err = t.Bind(context.WithoutCancel(ctx), box.ID); err != nil {
			return zero, err
		}
	}
	changed, err := s.awaitMachine(ctx, caller, conn, t)
	if err != nil {
		return zero, err
	}
	if err = s.attachKey(ctx, conn, t, key); err != nil {
		return zero, err
	}
	progressed := fresh || changed
	t.Setup.Progress = func(step string) { progressed = true; t.report(step) }
	target, err := installer.PrepareAgent(ctx, conn, t.SandboxID, t.Setup)
	if err != nil {
		return zero, err
	}
	current, latest, err := s.checkChat(ctx, caller, t.ProjectID)
	if err != nil {
		return zero, err
	}
	if !sameAccount(current, conn) {
		return zero, daytona.ErrForbidden
	}
	if active, err := s.chatKey(current, latest, t.Setup.Provider); err != nil || active != key {
		return zero, daytona.ErrForbidden
	}
	pinned, ok := latest.HostKey(conn.APIURL, target.Host, target.Port)
	if !ok || pinned.Status() != daytona.HostKeyConfirmed {
		_ = s.hostKeys.observe(ctx, conn, target.Host, target.Port)
		return zero, daytona.ErrHostKeyMismatch
	}
	target.HostKey = pinned.Confirmed
	target.SendSecrets = latest.Limits.SendProjectSecrets
	if progressed {
		t.report("ready")
	}
	return target, nil
}

// awaitMachine resumes the bound sandbox at most once.
func (s turnSetup) awaitMachine(ctx context.Context, caller coreaccess.Caller, conn daytona.Connection, t Turn) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, daytona.StartupTimeout)
	defer cancel()
	changed := false
	for {
		found, err := s.lifecycle.resolve(ctx, caller, t.SandboxID, daytona.ActionStart)
		if err != nil {
			return false, err
		}
		r := found.record
		if !sameAccount(found.conn, conn) || r == nil || r.ChatID != t.ChatID || r.ProjectID != t.ProjectID || r.DeletingAt != 0 {
			return false, daytona.ErrForbidden
		}
		switch found.remote.State {
		case daytona.StateStarted:
			return changed, nil
		case daytona.StatePaused, daytona.StateStopped:
			if !changed {
				changed = true
				if found.remote.State == daytona.StatePaused {
					t.report("resuming")
					_, err = s.Resume(ctx, caller, t.SandboxID)
				} else {
					t.report("starting")
					_, err = s.Start(ctx, caller, t.SandboxID)
				}
				if err != nil {
					return false, err
				}
			}
		case daytona.StateCreating, daytona.StateQueued, daytona.StateStarting, daytona.StateStopping, daytona.StatePausing:
		default:
			return false, fmt.Errorf("Daytona sandbox cannot start: %w", daytona.ErrState)
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// Serialize attachment with key removal. Check the recorded owner and the
// provider before placing a billable key in an existing sandbox.
func (s turnSetup) attachKey(ctx context.Context, conn daytona.Connection, t Turn, key daytona.ModelKey) error {
	s.connections.mu.Lock()
	defer s.connections.mu.Unlock()
	current, set, err := s.store.Connection(ctx)
	if err != nil {
		return err
	}
	if !set || !sameAccount(current, conn) {
		return daytona.ErrNotConfigured
	}
	state, err := s.store.State(ctx)
	if err != nil {
		return err
	}
	k, err := s.chatKey(conn, state, t.Setup.Provider)
	if err != nil || k != key || !state.Limits.Enabled {
		return daytona.ErrForbidden
	}
	exists, err := s.modelKeys.ours(ctx, conn, state, key.SecretName)
	if err != nil {
		return err
	}
	if !exists {
		return daytona.ErrForbidden
	}
	env := "OPENAI_API_KEY"
	if key.Provider == daytona.ProviderAnthropic {
		env = "ANTHROPIC_API_KEY"
	}
	attached, err := s.remote.SandboxSecrets(ctx, conn, t.SandboxID)
	if err != nil {
		return err
	}
	for _, a := range attached.Attachments {
		if a.Name == key.SecretName && a.Env == env {
			return nil
		}
		if a.Env == env || a.Name == key.SecretName {
			return daytona.ErrSecretNameTaken
		}
	}
	return s.remote.SetSandboxSecrets(ctx, conn, t.SandboxID, append(attached.Attachments, daytona.SecretAttachment{Name: key.SecretName, Env: env}), attached.ETag)
}

// sameAccount ignores the timestamp of a successful connection check.
func sameAccount(a, b daytona.Connection) bool {
	return a.ProjectID == b.ProjectID && a.APIURL == b.APIURL && a.APIKey == b.APIKey
}
