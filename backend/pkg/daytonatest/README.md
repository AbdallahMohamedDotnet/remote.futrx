# daytonatest

An in-memory stand-in for the part of the Daytona API that Remote uses, for
tests and for the `daytona-fake` development program. It is not part of the
Remote server: nothing under `cmd/remote` imports it.

It serves the contract's JSON shapes and error envelope, so the real Daytona Go
SDK runs against it, and it can be made to fail the way a real service does
(`Inject`: refusals, answers lost after the work was done, delayed answers;
`SetStaleSearch`; `Remove`; `Seed`). `Requests` records what it received.
It also serves `GET /config` without a key (`Options.SSHHost` and `SSHPort` name
the SSH gateway) and the secrets routes, which check Daytona's rules for names
and allowed hosts and never return a value; `Secret` reads one back for tests.
`Advance` moves its clock so state changes that take `Latency` finish.

`testdata/api-openapi-subset.json` is the part of Daytona's OpenAPI contract
(`clients/contract/api-openapi.json`, version `0.0.0-dev`, Apache-2.0) that
covers the routes the fake serves, with every schema they reach. It was
extracted with `jq`; `testdata/subset.jq` is the filter, applied to the
contract file. `Contract` checks the fake's responses, and the requests the
SDK makes, against it.
