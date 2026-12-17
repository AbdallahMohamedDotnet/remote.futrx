package runner

import "errors"

// ErrLineTooLong means the CLI printed a line longer than the runner reads;
// the line was skipped.
var ErrLineTooLong = errors.New("harness output line is too long")

// ErrUnsupportedSignIn means the bridge cannot yet run the harness's first
// sign-in method: it runs external, pasted-code, device-code, and api-key
// sign-in, or none, and saved accounts of a file-based login kept in files
// or of an api-key method, so far without a key form of several fields, saved
// accounts of a login kept in a folder, or a login kept in both files and a
// folder.
var ErrUnsupportedSignIn = errors.New("the adapter bridge does not run this sign-in method yet")

// ErrPlanModeUnsupported means a plan-mode run reached a harness whose
// manifest does not claim plan mode.
var ErrPlanModeUnsupported = errors.New("this harness has no plan mode")

// ErrAssetsNeedProject means a host run's launch spec placed assets, which
// only a project container takes.
var ErrAssetsNeedProject = errors.New("launch assets need a project container")

// ErrAssetsUnavailable means a project run's launch spec placed assets, but
// the platform was built without a way to place them.
var ErrAssetsUnavailable = errors.New("launch assets cannot be placed in project containers")

// ErrNoLauncher means the bridge was built without a way to start login
// commands.
var ErrNoLauncher = errors.New("no launcher for login commands")

// ErrCLINotInstalled means a sign-in could not start because the harness's
// CLI is not installed on the host.
var ErrCLINotInstalled = errors.New("the CLI is not installed on this server")

// ErrCodeRequired means a sign-in code was submitted empty.
var ErrCodeRequired = errors.New("paste the code the sign-in page shows")

// ErrNoSignIn means a code arrived while no sign-in was running.
var ErrNoSignIn = errors.New("no sign-in is running; start sign-in again")

// ErrInvalidHeader means a Machine fetch was given a header that is empty or
// would split into several.
var ErrInvalidHeader = errors.New("invalid fetch header")

// ErrNoPlanLimits means a saved account's plan-limit read answered without
// any limits.
var ErrNoPlanLimits = errors.New("the CLI reported no plan limits for this account")

// ErrConversationEnded means a CLI driven by Machine.Converse exited with a
// failure before its protocol finished.
var ErrConversationEnded = errors.New("the CLI exited before the conversation finished")

// ErrUnusableSetting means a Credentials.Settings file on the host is too
// large or not a regular file, so it is not published into containers.
var ErrUnusableSetting = errors.New("the setting file cannot be published")

// ErrNoAPIKey means a run of an api-key harness found no key the caller may
// use.
var ErrNoAPIKey = errors.New("no API key")

// ErrForeignLoginFile means an adapter's AccountKeeper wrote a login file
// that is neither a credential file nor a file directly inside the
// credential folder.
var ErrForeignLoginFile = errors.New("the login names a file outside the credentials")

// ErrRemoteNeedsAPIKey means a run on a remote machine was granted a
// subscription login or a saved account. Only an API key may run there, and
// a login never leaves this server.
var ErrRemoteNeedsAPIKey = errors.New("a remote machine runs only with an API key; a subscription login never leaves this server")

// ErrRemoteAssets means a launch asset for a remote machine names a path,
// folder, or mode that is not a clean one inside the machine's user home, or
// could not be written there.
var ErrRemoteAssets = errors.New("a launch asset cannot be placed on the remote machine: it must be a clean path inside the user's home")

// ErrRemoteAmbiguous means a prepared project named both a container and a
// remote machine, so there is no single place to run.
var ErrRemoteAmbiguous = errors.New("the project names both a container and a remote machine")

// ErrRemoteAccessUpdate means a saved account's login was to be updated on a
// remote machine, which never holds one.
var ErrRemoteAccessUpdate = errors.New("a remote machine holds no login to update")

// ErrRemoteNoKey means a run that must execute on a remote machine reached a
// harness that has no model key for remote machines.
var ErrRemoteNoKey = errors.New("this harness cannot run on a remote machine: it has no model key for one")

// ErrRemoteAccount means a run that must execute on a remote machine named a
// saved account. Such a run uses no account of this server.
var ErrRemoteAccount = errors.New("a run on a remote machine uses no account of this server, so it cannot name one")

// ErrRemoteAccountHome means a run that must execute on a remote machine
// required an account's isolated home, which a remote machine never has.
var ErrRemoteAccountHome = errors.New("a run on a remote machine has no account home to resume in")

// ErrRemoteNoProject means a run that must execute on a remote machine has no
// project, or the platform has no way to prepare one.
var ErrRemoteNoProject = errors.New("a run on a remote machine needs a project that can be prepared")
