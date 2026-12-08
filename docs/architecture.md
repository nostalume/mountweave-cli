# CLI architecture

mweave is a host for [Mountweave Core](https://github.com/nostalume/mountweave).
One saved mount can serve file commands and protocol clients.
The [CLI specification](specification.md) defines their observable contract.
The [contributor guide](../CONTRIBUTING.md) covers build, test, and extension.

```text
command or wizard ──► saved config ──► typed source and credential binding
                                              │
                                      native Driver instance
                                              │
                                    Core mount and authority
                                      │                  │
                                  file command       protocol adapter
```

## Ownership

| Boundary | Owner and invariant |
| --- | --- |
| Commands and saved settings | [Command definitions](../internal/cliapp/commands.go) own help and accepted arguments. The CLI persists public intent as one complete configuration snapshot. |
| Source and authorization | The [source catalog](../internal/cliapp/source.go) selects typed settings by source ID and named connection. Permission to use a local grant follows the provider account, scope, and credential recipient. |
| Files | Core owns addresses, mount selection, authorization, and file effects. The Driver owns native requests, root checks, paging, ranges, and receipts. |
| Export | The host owns listeners and client authentication. The Core adapter owns protocol framing, sessions, and request resources. Core checks paths and effects against each export's assigned principal. |
| Results | One operation result drives text and JSON. The CLI preserves partial or uncertain effects and owns publication of named local downloads. Diagnostics stay off stdout when it carries bytes. |

`cli.New` combines the [stock sources](../internal/stock/sources.go) and
any supplied extensions. `host.New` uses the caller's exact source set.
Both delegate to the same CLI runtime. The stock catalog can offer several
connections for one service. Presets expand into concrete settings before
saving, preserving the selected location when a preset later changes.
Follow the contributor guide for [storage source and export wiring](../CONTRIBUTING.md#change-a-driver-or-export).

## Settings and mount lifecycle

The CLI compares the edited snapshot under the writer lock before replacing
the configuration file. Saved host paths resolve from the actual
configuration directory. CLI operands for local files use the invocation
directory. A `--dry-run` takes the local validation path and reports pending
runtime checks. It leaves the live configuration and authorization untouched.
The [configuration guide](configuration.md) explains portable settings.

Mount setup verifies a native root before committing the record. Equal and
nested mount paths conflict. Virtual parents are derived from saved paths.
`mount list` and help open no Driver. A file command constructs only the
mounts it selects. A shell or server keeps its startup snapshot.

In the [mount runtime](../internal/cliapp/mount_runtime.go), successful
`Core.Install` transfers Driver ownership. The caller closes a rejected
instance. The [Pool host](../internal/cliapp/pool_config.go) admits members
before opening any. The Pool takes ownership of members on successful
construction and Core then owns the Pool. The Pool exposes exact keys and
owns the local index, remote catalog, placement, and degraded reads.
On retirement, Core stops admitting new uses, cancels
cursors, and waits for owned resources. The retired generation retains
ownership of any cleanup beyond the timeout.

The `trash:/` volume uses the same saved mount paths. The host resolves
virtual directories locally, then Core authorizes the native recycle
listing and manages the cursor. Recycled entries omit the live address.
Original path and deletion time are optional observations.

## Credentials and browser sessions

The absolute configuration entry path selects a binding table in the
current OS user's local state. Windows compares that path without regard to
case. The binding identifies the mount by path, source, connection, and
settings. JSON formatting alone does not change the binding. Managed
authorization records and browser profiles remain in the current user's
state under `credentials`. Windows uses per-user DPAPI for managed
authorization records. Linux uses private permissions for these records.
See [mount bindings](../internal/cliapp/mount_bindings.go) for identity rules
and the [configuration guide](configuration.md) for state locations.

The host checks credential recipient and scope before passing a credential
to the native source. Export credentials authenticate clients separately.
Drivers own provider-specific exchanges and account and root verification.
The host owns protected storage, leases, and publication. Static approvals
can be replaced by switching a mount. Reauthorizing a shared grant preserves
its account and scope. When a missing binding cannot be independently
verified, the replacement requires confirmation. A rotating grant holds a
writer lease through native cleanup. Pending or uncertain exchanges require
recovery before reuse.

[Website setup](../internal/stock/website_setup.go) supplies the production
profile and connects browser verification to mount publication. The
[shared browser launcher](../internal/website/lifecycle.go) owns only the
dedicated process, tab, and close path. Graceful close can fall back to
stopping and joining its own allocator before releasing the profile. The
[browser probe](../cmd/mweave-browser-check/README.md) uses the same launcher
with its own sessions and report directories.

## Export runtime

[Export setup](../internal/cliapp/export.go) defines the record and its
authorization scope for both the wizard and `--from`. [Serving](../internal/cliapp/serve.go)
assigns each listener its own Core principal and binds all listeners before
announcing readiness. A startup failure closes acquired resources. Shutdown
stops acceptance, drains requests within a shared budget, and waits for
retirement.

The [TCP listener](../internal/cliapp/serve_tcp.go) shares connection tracking
and shutdown for SFTP and FTP. SFTP owns bound handles. FTP owns passive
transfers. The [HTTP handlers](../internal/cliapp/serve_http.go) bind WebDAV,
JSON HTTP, and S3 to Core. S3 uses the original request target for signing,
routing, and native execution. The adapter owns multipart upload sessions.
The host owns private state and releases its lock after handlers and
maintenance finish. Core owns publication.
