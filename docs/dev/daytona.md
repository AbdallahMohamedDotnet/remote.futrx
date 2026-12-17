# Daytona sandboxes

## What it is

Remote can create and run sandboxes in a Daytona account. An administrator
connects one Daytona project with an API key. Users with the right permission
create sandboxes in it. Remote keeps a ledger of the sandboxes it made and who
owns them. The code is in `backend/internal/modules/daytona`.

## Build and install the application

This branch uses the embedded source catalog. Obtain the [private application
checkout](https://github.com/remote-futrx-apps/remote-app-daytona/tree/062c8dc5f2dbce277ed2a05ec41e2934eb4522c6)
and this Remote branch as sibling directories. Run these commands from the Remote
root on Linux with Go 1.26.10 and Node 24. Start with an empty staging path. Move any earlier staged package outside the catalog before rebuilding.

```bash
set -e
source_dir=../remote-app-daytona/applications/d/daytona
mkdir applications/daytona
cp -R "$source_dir"/{application.json,README.md,backend,ui} applications/daytona/
(cd frontend && npm ci && npm run build)
go test ./...
(cd backend && REMOTE_TEST_DAYTONA_APP=1 go test -count=1 -run Daytona ./cmd/remote)
(cd backend && go build -trimpath -o ../remote ./cmd/remote)
```

Run `tools/check origin/main` inside the private application checkout with its pinned SDK to verify the package tests separately. The staging directory is ignored by Git. Repeat this step for every clean
build. Keep the binary private because it contains the application source.
An ordinary checkout or an updater that builds from tracked files alone
will omit Daytona. The upstream Marketplace requires a separate reviewed
release and compatible host support.

Deploy the matching build with a Go toolchain available for the application
compiler. Open **Settings → Applications → Daytona → Install globally**.
The application contributes a sandbox panel and declares the permissions
below. Its Go backend selects agents and resource limits. The host runs
the dashboard, credentials, sandbox API, SSH transport and chat integration.
Remote migrates existing native grants and denies to the application keys.

A running global instance is required. Project profiles can restrict the
global profile further. A stopped project instance blocks its Daytona chats.
Before uninstalling, finish active sessions, delete unused cloud resources
and disconnect the account if retiring it. Stopping or uninstalling blocks
new requests but leaves the host ledger, saved connection and cloud resources
in place. Cloud charges can continue.

See the [installation screenshots](../assets/daytona/application/README.md).

## Permissions

| Permission | Scope | Allows |
| --- | --- | --- |
| `app.daytona.connection-manage` | platform | Connect the account, set limits, test the connection, set model keys, confirm SSH host keys |
| `app.daytona.sandboxes-view` | platform | See every sandbox in the Daytona project, read only |
| `app.daytona.sandboxes-manage` | platform | Start, stop, pause, resume, and delete any sandbox Remote made |
| `app.daytona.sandboxes-create` | platform | Create sandboxes and operate your own |
| `app.daytona.images-manage` | platform | See every image in the Daytona project |
| `app.daytona.usage-view` | platform | See spending and sandbox counts |
| `app.daytona.chats-run` | project | Run a project's chats in Daytona sandboxes |

None has a baseline. Administrators hold all of them. A sandbox the caller may
not see answers 404, the same as one that does not exist.

## Limits

Limits are set by the administrator and enforced when a sandbox is reserved:
enabled, sandboxes per user, sandboxes in total, CPU, memory, disk, idle
minutes, allowed images, and the network policy. Defaults are 2 per user, 10 in
total, 2 CPU, 4 GiB memory, 10 GiB disk, and 15 idle minutes. Daytona stays
off until an administrator enables it. `sendProjectSecrets` is a limit too. It
is false by default, and a state file from before it existed loads as false.
While Daytona is disabled, users can still
list, view, stop, pause, and delete, but not create, start, or resume. An empty
list of allowed images allows any image. Application permissions cannot be delegated. The limits are checked again inside the
ledger lock, so many requests at once cannot pass them.

## The key

- The key is stored only in `connection.json` (mode 0600 in a 0700 folder).
- The API never returns it. It reports whether a key is set and its last four
  characters, only for keys of 12 or more.
- Changing the address needs the key in the same request. A stored key is never
  sent to a new address.
- Unsafe addresses are refused. Redirects are not followed.
- `DAYTONA_V2_API_URL` set to another host makes Remote refuse every Daytona call.
- The key must name a project. Errors, logs, and audit entries never hold it.
  The same holds for model keys.

## Model keys

An administrator gives Remote one key for each model provider, `anthropic`
(host `api.anthropic.com`) and `openai` (host `api.openai.com`), so agents can
run in sandboxes. The key goes straight to Daytona as a project secret. Daytona
sends its value only to that one host, and never returns it.

- `PUT /api/daytona/model-keys/{provider}` with `{"apiKey": "..."}` answers
  `{provider, keySet, keyHint?, updatedAt?}`. `DELETE` answers 204. A provider
  Remote does not know answers 404. Both need `app.daytona.connection-manage` and
  are audited as `daytona.model_key.update` and `daytona.model_key.delete`. The
  provider is the audit target. The key and its hint are never audited.
- The secret is named `futrx_<installation id>_<provider>`. Its description is
  a fixed text that holds the installation id.
- Remote never overwrites, detaches, or deletes a secret it did not create. Before
  it sets or removes a key it reads the secret's description (never its value).
  No secret of that name: it writes with create-only, or has nothing to delete.
  The description is exactly Remote's: it replaces or deletes. Anything else: 409,
  "a secret with Remote's name exists in this Daytona project but was not created
  by Remote; rename or delete it in Daytona", and nothing changes in Daytona. A
  create-only write that loses a race gives the same answer. A retry after a lost
  answer works, because Remote finds its own description.
- Replacing a key writes the same secret name, so Daytona overwrites the value.
  Daytona's documentation says running sandboxes apply the new value without a
  restart. This is Daytona's documented behaviour; it has not been tested live.
- Remote never writes the key to disk, to the audit log, to a log, or to an
  error. In memory it is a `daytona.Secret`, which prints as `[redacted]`.
  `state.json` keeps only `{provider, secretName, daytonaProjectId, keyHint,
  updatedAt}`. The hint follows the connection's rule: the last four
  characters, for keys of 12 or more.
- The Daytona API key needs `read:secrets` and `write:secrets` to set a key, and
  `read:secrets` and `delete:secrets` to remove one. Remote checks this first and names the
  missing permissions. The connection test lists all three as optional
  permissions when they are missing.
- A key is set under the same lock as connection changes, so a key is saved
  whole or not at all. A set that failed or may not have happened keeps the old
  record.
- A delete asks Daytona first, also when Remote has no record, because an
  earlier answer may have been lost. A secret Daytona does not have counts as
  deleted. Only then does Remote forget the record. If Daytona fails, the record
  stays and the error is returned, so the call can be repeated.
- A set whose answer was lost, for a provider with no record, saves a record
  with `unconfirmed: true` and no hint (reported as no key set), so disconnect
  looks for the secret. A later successful set replaces it; an existing record is
  left alone.
- Saving a connection to another Daytona project leaves the model-key secrets
  in the old project; disconnect first to have them deleted.
- Daytona refuses to delete a secret that a sandbox still uses (409). Then
  Remote detaches that one secret from every sandbox of its ledger in the current
  Daytona project: it reads the sandbox's secrets, skips the sandbox if the
  secret is not attached or the sandbox is gone, and replaces the list with the
  other attachments, each under its own variable name, using the ETag it just
  read. On a stale revision it reads again and tries once more. Other secrets are
  never touched. Then it deletes once more. If Daytona still refuses, because a
  sandbox Remote did not create uses the key, the answer is 409, "a sandbox in
  Daytona still uses this key; delete that sandbox or detach the secret in
  Daytona, then try again", and the record stays. A detach that fails for another
  reason returns that error.
- Records belong to the Daytona project. Another project does not see them, and
  a delete there never touches or forgets them. A secret left behind counts as
  set only when the same Daytona project is connected again.
- Removing the connection (`DELETE /api/daytona/connection`) runs the same
  removal, under the same lock and within one `MutationTimeout`, for each key
  recorded for the current Daytona project. It always disconnects, and answers
  200 `{"remainingSecrets": [...]}` with the names it could not confirm deleted
  (`[]` when none). Those records stay, so connecting the same project again
  finds them. Those secrets must be deleted in Daytona. Only a failure to remove
  the connection itself is an error. The audit log gets one
  `daytona.connection.delete` entry.
- Both providers are always listed in `modelKeys` of the connection, anthropic
  first.

## SSH host keys

Remote reaches a sandbox over SSH through a gateway that Daytona names in its
public `GET /config` (`ssh_gateway.host` and `port`). Remote reads the gateway's
public host key, shows its SHA256 fingerprint, and trusts it only after an
administrator confirmed it.

- The reader (`integration/sshgateway`) starts an SSH handshake, takes the key
  in the host key callback, and stops. It never logs in. It offers the type it
  already knows first, then ed25519, ecdsa, and rsa. A certificate is refused.
  Any failure is `ErrHostUnreachable`, without detail.
- The `/config` request goes only to the connection's address, with no
  redirects and without the API key.
- `state.json` keeps, for each gateway and Daytona address, the key that was
  confirmed and the key that was seen last, each as `type base64`.
- Remote records what it sees when a connection is saved, when it is tested,
  and when it is read, at most once a minute. A failure never fails those
  calls and keeps what is stored. Seeing a key never confirms it.
- Status is `pending` while nothing is confirmed, `changed` when the gateway
  presents another key than the confirmed one, and `confirmed` otherwise. The
  connection lists them as `sshHostKeys`, with `fingerprint`, and
  `previousFingerprint` for a changed key.
- `POST /api/daytona/ssh-host-keys/confirm` with `{host, port, fingerprint}`
  needs `app.daytona.connection-manage` and is audited as
  `daytona.ssh_host_key.confirm`. The host and port must already be in the
  state for the current address, or the answer is 404: Remote never dials an
  address that Daytona did not name. It reads the key again, and confirms it
  only when its fingerprint is the one in the request. Otherwise the answer is
  409, "the host key is not the one shown, review it again", and the new key is
  recorded as seen. A gateway that cannot be read answers 502.

## Ownership

A sandbox is owned by the user who created it, by email and registration time.
If a user is removed and invited again, they do not inherit the old sandboxes.
An owner keeps access with `app.daytona.sandboxes-create`, or with
`app.daytona.chats-run` on the sandbox's project. An owner with neither loses
access, but the sandboxes stay and a manager can still operate them. Deleting a
project does nothing in Daytona: the sandbox stays in the ledger, an owner
without create loses access, and managers still see it. A remote sandbox is never deleted
silently, so it may keep costing money until someone deletes it. Removing a user or a project, or
disconnecting Daytona, only changes who can reach sandboxes. Sandboxes in the
Daytona project that Remote did not create are shown to viewers and never
operated.

## Create and recovery

A create writes a reservation to the ledger first, then calls Daytona with a
label that holds the request key. If the answer is lost, the label lets Remote
find the sandbox by searching, and a retry with the same `Idempotency-Key`
returns it. Only a refusal of the very first attempt releases the reservation.
Any other doubt keeps it and answers 502 with the fixed text "Daytona did not
confirm the sandbox. Check the list of sandboxes before creating it again." A
retry with the same `Idempotency-Key` still settles it. Ledger writes
after a Daytona call ignore the caller's cancellation.

## Reconcile

A pass runs every 5 minutes and compares the ledger with Daytona. It drops a
record only when Daytona says the sandbox is gone. It adopts labelled
orphans. It releases reservations that were never bound after 10 minutes. It
looks again at records marked as deleting after 5 minutes. If the search fails,
it changes nothing. A refused create may start a pass too, but not within 15
seconds of the last one, and it stops waiting when the request is cancelled.

## Failures

| Daytona says | Remote answers |
| --- | --- |
| 401 or 403 | 502, "Daytona refused the API key" |
| 404 from Daytona's own API | 404, the sandbox is gone |
| 404 from anything else | 502, "Daytona could not complete the request" |
| 402 | 502, budget exhausted |
| 429 | 502, rate limited |
| 400 or 422 | 400, Daytona rejected the request |
| 409 | 409, "Daytona reports a conflict" |
| 503 | 502, a Daytona refusal; a first create attempt releases its reservation |
| 500, a timeout, or a dropped answer | 502, outcome unknown |
| Not connected | 503 for a signed-in caller, 401 without a session |

## Limitations

- Daytona pauses a sandbox after 24 hours, whatever the idle setting.
- Search lags behind creates. A new sandbox may be missing from a search for a while.
- It has only been tested against the fake, not against Daytona. The fake serves
  `/config` and `/secrets/{name}`; the tests use a real in-process SSH server for
  host keys.
- A create whose answer stays lost holds its place under the limits for up to
  10 minutes. A sandbox found later than that is adopted without an owner, so
  only managers can operate it.
- Checking a connection is serialised and may take up to 15 seconds.

## For other modules

- Resolve a sandbox with `Service.Resolve(ctx, caller, id, action)`.
- Create one for a project with
  `Service.Create(ctx, caller, CreateInput{ProjectID: ...}, key)`. A stable key
  makes it an ensure: the same key returns the same sandbox.
- `app.daytona.chats-run` is checked inside `Create`, and for owners in `Resolve`.

## Running against the fake

From `backend/`:

    go run ./cmd/daytona-fake -seed 2

It prints a key. In Remote, connect `http://127.0.0.1:8099` with that key. The
fake listens on loopback only and refuses any other address. It is not part of
the server, and the server's build does not contain it.

## Running a project chat

A normal chat keeps its existing execution path. To opt in, create a project
chat with `runLocation` set to `daytona` and a supported provider (`claude` or
`codex`). Remote checks the project membership and project permission, then
records the HTTPS Git origin, branch and commit from the server's checkout.
The browser cannot choose the SSH destination or supply a sandbox ID.

1. The first prompt reserves a persistent sandbox under the user's limits.
   The server binds its ID to the chat before installing anything. A later
   turn starts or resumes that machine as needed. If someone deletes the
   sandbox the chat history remains but the next turn fails.
2. Remote attaches the selected provider's host-restricted Daytona secret.
   The image needs Git, Node, npm, Bash, setsid and timeout. Its network
   policy must allow the Git origin, npm packages and the model provider.
   Setup clones the recorded commit into `$HOME/futrx-workspace` and installs
   the pinned CLI. It leaves existing edits there on subsequent turns.
3. Remote checks access again and launches the agent via the pinned SSH
   gateway. One connection carries the agent protocol and a second monitors
   cancellation. Losing the connection can end a turn. No local fallback runs.
4. The sandbox detail screen provides file editing, a terminal and short-lived
   preview links. Treat those URLs as credentials until they expire. A user
   with terminal access can run arbitrary programs in that sandbox and use
   the model allowance, even if the provider hides the key value.

A prompt uses the committed snapshot. Push the revision first. Local changes,
untracked files and Git credentials do not transfer. The sandbox must be able
to fetch the origin without interactive authentication. Push work from the
sandbox before deleting it. Deleting the chat alone leaves the sandbox and its
charges in place.

### Release checks

Before enabling this for users, verify the fingerprint independently and use
an isolated Daytona v2 project with a spending limit. Exercise both providers,
including a second turn after pause, cancellation, a revoked project grant,
a file saved in the sandbox and a preview after expiry. Verify the host
checkout is unchanged. Remove test sandboxes and keys afterwards. The API
fixture and SSH protocol tests cannot establish production gateway behavior.
