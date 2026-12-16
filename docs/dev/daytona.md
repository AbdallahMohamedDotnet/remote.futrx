# Daytona sandboxes

## What it is

Remote can create and run sandboxes in a Daytona account. An administrator
connects one Daytona project with an API key. Users with the right permission
create sandboxes in it. Remote keeps a ledger of the sandboxes it made and who
owns them. The code is in `backend/internal/modules/daytona`.

## Permissions

| Permission | Scope | Allows |
| --- | --- | --- |
| `daytona.connection.manage` | platform | Connect the account, set limits, test the connection |
| `daytona.sandboxes.view` | platform | See every sandbox in the Daytona project, read only |
| `daytona.sandboxes.manage` | platform | Start, stop, pause, resume, and delete any sandbox Remote made |
| `daytona.sandboxes.create` | platform | Create sandboxes and operate your own |
| `daytona.images.manage` | platform | See every image in the Daytona project |
| `daytona.usage.view` | platform | See spending and sandbox counts |
| `daytona.chats.run` | project | Run a project's chats in Daytona sandboxes |

None has a baseline. Administrators hold all of them. A sandbox the caller may
not see answers 404, the same as one that does not exist.

## Limits

Limits are set by the administrator and enforced when a sandbox is reserved:
enabled, sandboxes per user, sandboxes in total, CPU, memory, disk, idle
minutes, allowed images, and the network policy. Defaults are 2 per user, 10 in
total, 2 CPU, 4 GiB memory, 10 GiB disk, and 15 idle minutes. Daytona stays
off until an administrator enables it. While it is disabled, users can still
list, view, stop, pause, and delete, but not create, start, or resume. An empty
list of allowed images allows any image. Only `daytona.sandboxes.create` and
`daytona.chats.run` can be delegated. The limits are checked again inside the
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

## Ownership

A sandbox is owned by the user who created it, by email and registration time.
If a user is removed and invited again, they do not inherit the old sandboxes.
An owner keeps access with `daytona.sandboxes.create`, or with
`daytona.chats.run` on the sandbox's project. An owner with neither loses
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
Any other doubt keeps it and answers 502, asking the caller to retry with the same `Idempotency-Key`. Ledger writes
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
| 401 or 403 | 502, the stored key was refused |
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
- It has only been tested against the fake, not against Daytona.
- A create whose answer stays lost holds its place under the limits for up to
  10 minutes. A sandbox found later than that is adopted without an owner, so
  only managers can operate it.
- Checking a connection is serialised and may take up to 15 seconds.

## For other modules

- Resolve a sandbox with `Service.Resolve(ctx, caller, id, action)`.
- Create one for a project with
  `Service.Create(ctx, caller, CreateInput{ProjectID: ...}, key)`. A stable key
  makes it an ensure: the same key returns the same sandbox.
- `daytona.chats.run` is checked inside `Create`, and for owners in `Resolve`.

## Running against the fake

From `backend/`:

    go run ./cmd/daytona-fake -seed 2

It prints a key. In Remote, connect `http://127.0.0.1:8099` with that key. The
fake listens on loopback only and refuses any other address. It is not part of
the server, and the server's build does not contain it.
