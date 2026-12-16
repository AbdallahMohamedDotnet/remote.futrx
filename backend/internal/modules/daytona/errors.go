package daytona

import "errors"

var (
	// ErrNotConfigured means no Daytona connection is saved.
	ErrNotConfigured = errors.New("Daytona is not configured")
	// ErrDisabled means an administrator has not enabled Daytona sandboxes.
	ErrDisabled = errors.New("Daytona sandboxes are disabled")
	// ErrForbidden means the caller may not do what it asked.
	ErrForbidden = errors.New("permission denied")
	// ErrNotFound means the sandbox or image does not exist, or the caller
	// may not know that it does.
	ErrNotFound = errors.New("not found")
	// ErrForeign means the sandbox was not created by this Remote
	// installation, so it can be seen but not operated.
	ErrForeign = errors.New("not created by this Remote installation")
	// ErrInvalid wraps every reason a request is refused as malformed.
	ErrInvalid = errors.New("invalid request")
	// ErrState means the sandbox's state does not allow the action.
	ErrState = errors.New("the sandbox is not in a state that allows this")
	// ErrUserLimit means the owner has as many sandboxes as the limit allows.
	ErrUserLimit = errors.New("per-user sandbox limit reached")
	// ErrTotalLimit means the Daytona project has as many sandboxes as the
	// limit allows.
	ErrTotalLimit = errors.New("total sandbox limit reached")
	// ErrSizeLimit means a sandbox asked for more than a limit allows.
	ErrSizeLimit = errors.New("sandbox size limit exceeded")
	// ErrIdempotencyConflict means the key was used for a different request.
	ErrIdempotencyConflict = errors.New("the Idempotency-Key was used for a different request")
	// ErrCreateInProgress means the create for this key is still running.
	ErrCreateInProgress = errors.New("a create with this Idempotency-Key is still in progress")
	// ErrCreateUncertain means Daytona did not confirm whether it created
	// the sandbox.
	ErrCreateUncertain = errors.New("Daytona did not confirm the sandbox. Check the list of sandboxes before creating it again.")
	// ErrDaytonaCredentials means Daytona refused the API key.
	ErrDaytonaCredentials = errors.New("Daytona refused the API key")
	// ErrHostKeyMismatch means the SSH host key a server presents is not the
	// one the administrator was shown.
	ErrHostKeyMismatch = errors.New("the host key is not the one shown, review it again")
	// ErrHostUnreachable means the SSH host key could not be read from the
	// server.
	ErrHostUnreachable = errors.New("the host key could not be read from the server")
	// ErrModelKeyInUse means Daytona still refuses to delete a model key's
	// secret because a sandbox uses it.
	ErrModelKeyInUse = errors.New("a sandbox in Daytona still uses this key; delete that sandbox or detach the secret in Daytona, then try again")
	// ErrSecretNameTaken means a Daytona secret with the name Remote would use
	// exists and was not created by this installation, so Remote leaves it
	// alone.
	ErrSecretNameTaken = errors.New("a secret with Remote's name exists in this Daytona project but was not created by Remote; rename or delete it in Daytona")
	// ErrRemoteStale means a sandbox's secrets changed while Remote was
	// changing them.
	ErrRemoteStale = errors.New("the sandbox's secrets changed meanwhile")
	// ErrRemoteConflict means Daytona refused the request as conflicting.
	ErrRemoteConflict = errors.New("Daytona reports a conflict")
	// ErrRemoteBudget means Daytona's budget is spent or its account is suspended.
	ErrRemoteBudget = errors.New("the Daytona budget is spent or the account is suspended")
	// ErrRemoteRateLimit means Daytona is rate limiting Remote.
	ErrRemoteRateLimit = errors.New("Daytona is rate limiting requests, try again shortly")
	// ErrRemoteRejected means Daytona refused the request as malformed.
	ErrRemoteRejected = errors.New("Daytona rejected the request")
	// ErrRemoteUnavailable means Daytona answered that it could not do the
	// work. Nothing was done.
	ErrRemoteUnavailable = errors.New("Daytona could not complete the request")
	// ErrRemoteUncertain means a request to Daytona may or may not have
	// taken effect: the answer was lost.
	ErrRemoteUncertain = errors.New("Daytona did not answer")
)
