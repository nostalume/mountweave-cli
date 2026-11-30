# Contributing to mweave

Use the [architecture](docs/architecture.md) to find the owner of a change
and the [CLI specification](docs/specification.md) to check its contract.
The CLI owns command behavior, configuration, credential binding, and
listener orchestration. Core owns file semantics, Drivers, and protocol
adapters. Changes to those components start in the
[Core contributor guide](https://github.com/nostalume/mountweave/blob/main/CONTRIBUTING.md).

## Build and test locally

Use the Go version declared in [go.mod](go.mod), currently Go 1.27.0 or
newer. Run commands from the CLI checkout unless a step says otherwise.

### Link a local Core checkout

Place clean checkouts of `mountweave-cli` and `mountweave` in the same
parent directory. In that parent, create the workspace once. If it
already contains a `go.work`, add the same entries with `go work use`.

```sh
go work init ./mountweave-cli
go work use -r ./mountweave
cd mountweave-cli
go env GOWORK
go list -m github.com/nostalume/mountweave github.com/nostalume/mountweave/drivers/quark/cdp
```

Clear a previously set `GOWORK=off` with `unset GOWORK` in Bash or
`Remove-Item Env:GOWORK -ErrorAction SilentlyContinue` in PowerShell.
`go env GOWORK` should identify the intended workspace. The two module
paths above check that the root and a nested Driver module are selected
as workspace modules. Add newly created Core module directories to the
workspace. Keep `go.work` and `go.work.sum` in the parent directory.

### Verify the independent build

Use `export GOWORK=off` in Bash or `$env:GOWORK = 'off'` in PowerShell.
Set `GOTOOLCHAIN=local` the same way to reproduce CI's toolchain selection.
Use this mode to check the exact versions pinned by the CLI. For an
unpublished Core batch, use its verified candidate module proxy. The
public build requires the pinned versions and checksums to resolve on the
intended Go proxy.

Run the [CI checks](.github/workflows/ci.yml) in both workspace modes
for coordinated changes. The `mweave_pool` tag enables the optional Pool.

```sh
go test -mod=readonly -tags=arrow_json_stdlib ./...
go vet -mod=readonly -tags=arrow_json_stdlib ./...
go test -mod=readonly '-tags=arrow_json_stdlib,mweave_pool' ./...
go vet -mod=readonly '-tags=arrow_json_stdlib,mweave_pool' ./...
```

For a Windows source build, use
`go build -mod=readonly -tags=arrow_json_stdlib -trimpath -o ../mweave.exe .`.
For Linux, name the output `../mweave`. To cross-compile a Linux amd64
artifact from Windows, set `$env:GOOS = 'linux'`, `$env:GOARCH = 'amd64'`,
and `$env:CGO_ENABLED = '0'` in a separate PowerShell session before
building. Use the matching tag set for each build.

## Change a Driver or export

### Add a storage source

1. Implement native file behavior in the Core Driver. Reuse an existing
   Driver when only the default endpoint or setup values differ.
2. Define the typed public options and register the source ID and its
   connection in the [stock catalog](internal/stock/sources.go). Use the
   same prepared record for guided setup and `--from`. Keep provider
   identities and credential recipients explicit in the route. The mount
   runtime constructs a fresh Driver and transfers ownership to Core on
   successful install.
3. Extend the [catalog fixture](internal/stock/catalog_test.go) for
   new routes or defaults. Use the existing authorization or
   [website fixture](internal/stock/website_test.go) for setup effects
   and cleanup. Document inputs and capabilities in the
   [operator source catalog](docs/sources.md).

### Add an export

1. Implement wire behavior in a Core protocol adapter. Use one principal
   for its requests and let Core decide which paths and effects it admits.
2. Add the protocol's name, defaults, accepted fields, and credential
   input to [export setup](internal/cliapp/export.go). Wire the adapter
   through `prepareEndpoint` in [serve.go](internal/cliapp/serve.go) and
   the existing [HTTP](internal/cliapp/serve_http.go) or
   [TCP](internal/cliapp/serve_tcp.go) listener path.
3. Extend `TestProtocolExports` with a real client against a closed
   fixture. Check access to a sibling path, the exact export root,
   rejected writes, and listener cleanup. For retained resources,
   verify restart and cancellation. Add a client workflow to the
   [operator export guide](docs/exports.md).

## Custom builds

The [stock library entry point](cli/cli.go) adds custom
`cli.NewSource` sources to the standard catalog. The
[explicit host](cli/host/host.go) uses the exact set passed to `host.New`.
For example, `host.New(local.Source(), webdav.Source(), custom)` selects
the [Local](cli/source/local) and [WebDAV](cli/source/webdav) packages
alongside a custom storage source. Omitted sources remain visible in
saved mount listings as unavailable.

With `host.NewSource`, use a struct with explicit JSON tags for public
settings. The `prepare` callback validates those settings and returns a
`host.PreparedSource`. Its `Open` constructs the native Driver. Prompt for
public settings or pass a nil prompt for record-only setup. Refer to
credentials separately. Set `CredentialOrigin` to the actual recipient's
stable identity and `CredentialAccount` when the account is part of
that boundary.

## Verification and delivery

Use closed fixtures, disposable configuration, and synthetic credentials.
Extend the closest existing check. Keep stdout, effects, and cleanup in
scope when changing the commands that own them.

| Change | Fixture |
| --- | --- |
| Command parsing, settings, or source availability | `TestSelectedHost` in [cli/host](cli/host), `TestDefaultConnections` in [internal/stock](internal/stock), and `TestConfigContenders` for concurrent saves. |
| Credential binding or website setup | `TestCredentialRecipientBeforeOpen` and `TestWebsiteMountTransaction`. Review the [browser probe checks](cmd/mweave-browser-check/README.md#closed-fixtures) for browser-related changes. |
| Export scope and release | `TestProtocolExports`, `TestExportListenerFailure`, and `TestS3MultipartRestart` in [internal/cliapp](internal/cliapp). |
| Private Pool members | `TestPoolMountWorkflow` in [internal/stock](internal/stock) with the Pool build tags. |

For example, the S3 test launches and restarts a local host process
using the test executable and an isolated data directory.

```sh
go test -mod=readonly -count=1 -v -run '^TestS3MultipartRestart$' ./internal/cliapp
```

## Prepare a release

Reproduce the independent build and check CI at the target revision.
The [release workflow](.github/workflows/release.yml) builds and tests
the default Linux and Windows amd64 archives from a clean tag reachable from
`main`. Check `mweave version --json` and `go version -m` for the
intended tag, revision, and `vcs.modified=false`. Compare `SHA256SUMS`,
then try the [quick start](README.md#mount-a-folder) from the unpacked
archive outside the checkout.

Review the artifacts in a draft before publishing. Update the Nix and
Scoop metadata to the same versioned assets and digests and verify the
package channels. Keep the [release history](CHANGELOG.md) about observable
changes and migration steps.
