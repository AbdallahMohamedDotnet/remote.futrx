package service

import (
	"context"
	"errors"
	"net"
	"strconv"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/daytona"
)

// auditor writes the module's audit entries.
type auditor struct {
	recorder coreaudit.Recorder
}

// record writes the outcome of an operation to the audit log. Only the
// module's own error texts are kept: any other failure is recorded as
// "failed", so no secret or foreign text can reach the log.
func (a auditor) record(ctx context.Context, caller coreaccess.Caller, action string, target coreaudit.Target, projectID string, err error) {
	entry := coreaudit.Result(action, target, nil, err)
	entry.ProjectID = projectID
	entry.Actor = coreaudit.Actor{Email: coreaccess.NormalizeEmail(caller.Email), Sub: caller.Sub, IsAdmin: caller.IsAdmin}
	if err != nil {
		entry.Error = auditText(err)
	}
	a.recorder.Record(ctx, entry)
}

// sandboxTarget names a sandbox in the audit log. An identifier that could
// not be one is caller text of any length, so it is left out.
func sandboxTarget(id, name string) coreaudit.Target {
	if !daytona.ValidID(id) {
		id = ""
	}
	return coreaudit.Target{Type: coreaudit.TargetDaytonaSandbox, ID: id, Name: name}
}

// connectionTarget names the connection in the audit log.
func connectionTarget() coreaudit.Target {
	return coreaudit.Target{Type: coreaudit.TargetDaytonaConnection}
}

// modelKeyTarget names a provider's model key in the audit log. A provider
// Remote does not know is caller text of any length, so it is left out.
func modelKeyTarget(provider string) coreaudit.Target {
	if _, known := daytona.ProviderHost(provider); !known {
		provider = ""
	}
	return coreaudit.Target{Type: coreaudit.TargetDaytonaModelKey, Name: provider}
}

// hostKeyTarget names a gateway's host key, as host:port, in the audit log. An
// address that could not be one is caller text of any length, so it is left
// out.
func hostKeyTarget(host string, port int) coreaudit.Target {
	name := ""
	if daytona.ValidHost(host) && daytona.ValidPort(port) {
		name = net.JoinHostPort(host, strconv.Itoa(port))
	}
	return coreaudit.Target{Type: coreaudit.TargetDaytonaHostKey, Name: name}
}

// denial reports whether err means the caller was refused or may not know the
// sandbox, which the audit log keeps even for a read.
func denial(err error) bool {
	return errors.Is(err, daytona.ErrForbidden) || errors.Is(err, daytona.ErrNotFound)
}

// recordProject is the Remote project a record belongs to, or empty.
func recordProject(record *daytona.Record) string {
	if record == nil {
		return ""
	}
	return record.ProjectID
}

// auditAction is the audit log's name for an action on one sandbox.
func auditAction(action string) string {
	switch action {
	case daytona.ActionStart:
		return coreaudit.ActionDaytonaSandboxStart
	case daytona.ActionStop:
		return coreaudit.ActionDaytonaSandboxStop
	case daytona.ActionPause:
		return coreaudit.ActionDaytonaSandboxPause
	case daytona.ActionResume:
		return coreaudit.ActionDaytonaSandboxResume
	case daytona.ActionDelete:
		return coreaudit.ActionDaytonaSandboxDelete
	}
	return coreaudit.ActionDaytonaSandboxView
}

// auditText is the text an audit entry keeps for err.
func auditText(err error) string {
	for _, known := range []error{
		daytona.ErrNotConfigured, daytona.ErrDisabled, daytona.ErrForbidden, daytona.ErrNotFound,
		daytona.ErrForeign, daytona.ErrInvalid, daytona.ErrState, daytona.ErrUserLimit,
		daytona.ErrTotalLimit, daytona.ErrSizeLimit, daytona.ErrIdempotencyConflict,
		daytona.ErrCreateInProgress, daytona.ErrCreateUncertain, daytona.ErrDaytonaCredentials,
		daytona.ErrRemoteConflict, daytona.ErrRemoteBudget, daytona.ErrRemoteRateLimit,
		daytona.ErrRemoteRejected, daytona.ErrRemoteUnavailable, daytona.ErrRemoteUncertain,
		daytona.ErrHostKeyMismatch, daytona.ErrHostUnreachable, daytona.ErrModelKeyInUse, daytona.ErrSecretNameTaken, daytona.ErrRemoteStale,
	} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	return "failed"
}
