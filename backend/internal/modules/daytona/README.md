# Daytona

## Owns

Running sandboxes in a Daytona account on behalf of Remote users:

- The connection to one Daytona project: address, API key, and project. It is
  verified against Daytona before it is saved, and a failed check keeps the old
  one. A changed address needs the key in the same request.
- The limits an administrator sets, and the checks that enforce them while a
  sandbox is reserved.
- The ledger of sandboxes Remote created, who owns them, and what is in flight.
- Create, list, read, start, stop, pause, resume, and delete, each authorised
  and audited by the service. The handler reads the caller and maps errors.
- Model keys: the key of each model provider, handed straight to Daytona as a
  project secret limited to the provider's host. Remote keeps the secret's
  name, the key's last characters, and a time, never the key.
- SSH host keys: the public key of the gateway Daytona names, shown by
  fingerprint and trusted only after an administrator confirms it.
- Recovery: a retried create finds its sandbox again, and a periodic pass
  compares the ledger with Daytona.

## Permissions

The catalog loads seven non-delegable permissions from
`applications/daytona/application.json`. Only `app.daytona.chats-run` has
project scope. The other six apply server-wide. Administrators can grant
them under Settings → Permissions → Applications.

On startup Remote renames the former Daytona keys in stored assignments and
role rules, preserving allows, denies and scopes. It records each change in
the permission audit log. Back up the policy before upgrading if you need
to roll back to a build that only understands the former keys.

## Storage

`DATA_DIR/daytona/connection.json` holds the key (mode 0600, folder 0700).
`DATA_DIR/daytona/state.json` holds the limits, the installation identity, the
ledger, the model key records, and the SSH host keys. Both are replaced through a temporary file. A file that cannot be
read is an error and is never reset.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/daytona/status` | Connected, enabled, reachable, and what the caller may do |
| `GET` `PUT` `DELETE` | `/api/daytona/connection` | Read, replace, or remove the connection (removing answers 200 with the secrets that remain in Daytona) |
| `POST` | `/api/daytona/connection/test` | Check the stored connection |
| `PUT` `DELETE` | `/api/daytona/model-keys/{provider}` | Give Daytona a provider's key, or delete it |
| `POST` | `/api/daytona/ssh-host-keys/confirm` | Confirm a gateway's SSH host key by fingerprint |
| `GET` `PUT` | `/api/daytona/limits` | Read or replace the limits |
| `GET` | `/api/daytona/images` | Images the caller may use |
| `GET` | `/api/daytona/usage` | Spending and sandbox counts |
| `GET` `POST` | `/api/daytona/sandboxes` | List or create |
| `GET` `DELETE` | `/api/daytona/sandboxes/{id}` | Read or delete |
| `POST` | `/api/daytona/sandboxes/{id}/{start,stop,pause,resume}` | Change state |

Status codes: 401 without a session, 403 without the permission, 404 for a
sandbox the caller cannot see, 400 for an invalid request, 409 when busy, a
limit is reached, an Idempotency-Key is reused, or a host key is not the one shown, 503 when not connected or not enabled, and 502 when Daytona
fails or does not answer.

## Integrations

`integration/daytonaapi` is the only package that imports the Daytona SDK. It
implements the service's `Remote` and maps Daytona's refusals to the module's
own errors without the key, the address, or Daytona's words. It refuses
redirects and any host the connection does not name. It also writes and
deletes secrets and reads the gateway from Daytona's public `/config`, without
the key. `integration/sshgateway` reads the public host key a server presents
and never logs in. `pkg/daytonatest` and
`cmd/daytona-fake` are an in-memory Daytona for tests and local runs and are
not part of the server.

## Depends on

- `golang.org/x/crypto/ssh`: host keys and fingerprints.
- `core/access`: permission checks for the manifest actions.
- `core/audit`: the `daytona.*` actions.
- `core/transport` and `core/storage`: the caller, JSON, and file writes.
- The user and project modules, through small ports, for registration times
  and project lookup.

See `docs/dev/daytona.md` for behaviour, failures, and limitations.
