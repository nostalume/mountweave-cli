# CLI specification

This reference defines observable behavior for CLI changes and machine
clients. Use the [contributor guide](../CONTRIBUTING.md) for the owning code
and fixtures. The [operator guide](../README.md) covers setup and use.

## Connect a mount

The CLI validates the mount path and source route, prepares typed settings
and the credential binding, verifies the native root, then commits the
configuration. With an explicit path, validate it
before source prompts. Without one, ask for a path with no default. Retry a
missing, invalid, or conflicting path in the wizard.

Candidate settings may be reviewed before or after native verification.
Both flows commit only after verification and confirmation. Resolving a
credential checks its intended recipient and scope. Rebinding an account
that cannot be matched to the old authorization requires confirmation.
Configured mounts use the credential referenced by their saved settings or
the matching local binding. See the [operator configuration guide](configuration.md)
for input formats and recovery.

## Commands and arguments

Use `mweave [--config FILE] COMMAND [OPTIONS] OPERANDS`. The config flag
selects a file. Otherwise read `config.json` in the
[default application directory](configuration.md#configuration-and-secrets).
Command options can appear before or after operands. `--` ends option
parsing. Unknown options and duplicate scalar values are usage errors. Local
file operands use the host's path rules. Mounted addresses are relative to the
mounted root when the leading slash is omitted.

### Command navigation

`mweave help` and `mweave --help` show the available commands. Show file
operations first. Show `serve` under protocol access when the build includes
it. Under settings, list `mount` and `export` for their respective settings.

`mweave mount --help` and `mweave export --help` show the commands for
each group. `mweave mount add --help` shows the supported source types,
their option names and how to use `--from`. A leaf command's `--help`
shows its usage and options. `--from FILE` reads one configuration record
for the current command. Use `--from -` to read it from stdin. Every help
scope works without loading
configuration, constructing a Driver or opening a listener. `version`
reports the build under the same conditions. Help and version support `--json`. Use `--config` to select settings and
`--timeout` for commands that perform a bounded operation. `mount list`
only reads local state. The outer `shell` takes `--config`. The `serve` command takes
`--config` and `--json`. Leaf help lists the available options.

### File commands

| Command | Behavior |
| --- | --- |
| `ls [ADDRESS]` | List one directory, defaulting to the mounted root `/`. Text shows one name per line with `/` after directory names. `--limit N` caps the number of entries. |
| `stat ADDRESS` | Show information about one entry. |
| `get ADDRESS FILE\|-` | Download to a new local file or stream bytes to stdout with `-`. The named form publishes the completed file and refuses to replace an existing destination. |
| `put FILE\|- ADDRESS` | Upload a local file or stream from stdin. The opened file supplies its length when known. For stdin, `--size BYTES` supplies an explicit length when the selected Driver requires it. |
| `cp SOURCE TARGET`, `mv SOURCE TARGET` | Use a complete target path or end the target with `/` to place the source in an existing directory. `cp -r` copies a tree. |
| `mkdir PATH` | Create a directory. |
| `trash [-r] ADDRESS` | Recycle one file. Use `-r` for the whole tree when the source can recycle the directory as one entry. |
| `rm [-r] ADDRESS`, `rmdir PATH` | Permanently delete one file, a tree with `-r`, or an empty directory with `rmdir`. |

Listing above a saved mount reads the mount layout without opening the source.
Use `ls trash:/` to browse saved mount points without connecting to them.
`ls trash:/drive` uses the same mount name for every source. The driver lists
only the recycled items it can verify belong to that mount. A mount without
recycle-bin listing support returns `unsupported_operation`.
If a source is mounted at `/`, `ls trash:/` lists that source's recycle bin.
The shell supports `cd trash:/drive`, relative listings, and `pwd`. Moving up
stays inside the view. Use `cd /` to return to the live tree. Recycled entries
show their deletion time and original path when available. An original path
can now refer to another file. Recycle-bin paths are browse-only.

For `mv`, `cp` and local-file `put`, a target ending in `/` is an existing
mounted directory. For example, `mweave mv /drive/report.pdf /drive/archive/`
prefers `report.pdf` and may place it under an unused name. The command
reports the actual destination in text and JSON. Directory placement
preserves occupants. A driver may allocate the name during its native move;
otherwise Core selects a candidate and uses an exclusive operation. A
concurrent creation can occupy that candidate before the operation commits.
Standard input and `--replace` take complete target paths. An explicit
`key:` address always names the exact key, including its trailing slash.

Ordinary writes and copies create a new destination. A file `put --replace`
or `cp --replace` selects Core complete publication and allows replacement
or creation. A conflicting directory or an unavailable native guarantee
returns the Core error. Recursive copy takes tree paths and is incompatible
with `--replace`. Directory plans use serial execution and host defaults of
10,000 entries and 8 MiB of relative-path bytes.

Deletion asks Core for the selected effect. The source must guarantee that
effect for the selected item or return `unsupported_operation` before
changing it. `rm -r` shows the mounted path and defaults to cancel. Scripts
and JSON calls pass `-y` to confirm. `-y` only skips the prompt. Recursive
deletion requires a path inside a mount. `rmdir` requires the directory to
be empty at deletion time. Protocol exports follow their own deletion contracts.

Local complete publication uses `staging_directory` and `max_staging_bytes`.
Choose a private staging directory outside the mounted directory on the
same filesystem. On Linux, Local writes that require exact name lookup can
return `unsupported_operation` on unverified filesystems such as WSL Windows
shares (9p). S3 complete publication uses `part_size` and
`max_buffered_bytes`. The selected Driver and its service determine which
mutation guarantees are available.

### Interactive shell

`mweave shell [PATH]` opens a terminal session at the specified mounted
directory or at `/`. Enter file commands with their usual options. `cd PATH`
changes the mounted directory, `pwd` prints it, and `exit` or end of input
closes the session. Bare `ls` lists the current directory. Mounted paths
starting with a separator are absolute. Relative mounted paths can use
`.` and `..`. Local paths resolve from the process working directory and
`key:` addresses keep their exact meaning.

Quote arguments with spaces using single or double quotes. Backslashes remain
literal so Windows paths can be entered as written. File transfers in the
Shell use named local files. `--config` is set when opening the session.
Individual file commands accept `--timeout` and `--json`. Use one-shot
commands with `-` for pipelines and `--size` for uploads from stdin.

The shell reads settings once and opens sources on demand. A failed command
returns to the prompt. Ctrl+C cancels the current operation. On exit, the
session closes the sources it opened.

### Settings and protocol access

| Command | Behavior |
| --- | --- |
| `mount list` | Show saved mounts, connection availability and local configuration or credential problems. |
| `mount add [PATH]` | Add a mount. Run without a path to choose it during setup. Use `--from FILE` or `--from -` to supply a complete record. |
| `mount edit [PATH]` | Edit settings or reconnect a mount. Reconnecting a managed mount changes its local connection. Run without a path to select a mount by number. Edit with `--from`, `--json` or `--reconnect` requires a path. Use `--reconnect` for website mounts to select Reconnect by default. |
| `mount remove PATH` | Remove a saved mount. |
| `export add` | Save an export through guided setup or with `--from FILE` or `--from -`. |
| `serve` | Start listeners for the saved exports. See [Protocol setup](#protocol-setup). |

`mount add --from FILE` reads a complete mount record, including `at`. For
`mount edit PATH --from FILE`, `PATH` identifies the saved mount and the
record describes its replacement. These commands use the same validation and
protected references as the main configuration.

Append `--dry-run` to a prepared record for a mount add, mount edit or
export add. The preview performs local validation and reports checks that
require runtime access. It opens no source and writes no state.

### Addressing

`nas/report.pdf` and `/nas/report.pdf` address the same mounted path. The CLI
accepts both slash styles in mounted paths. Directory commands such as `ls`
and `mkdir`, mount paths and export roots also accept a final separator.
Path segments retain their case and spaces. One-shot tree paths reject
empty segments and `.` or `..`. The interactive shell resolves `.` and
`..` relative to its current mounted directory. Saved configuration and
records passed with `--from` use absolute mounted paths.

Use a single quoted argument such as `'key:/objects:a//b'` for a native key.
The colon after the mount separates it from the key. Encode a literal colon
or percent in the mount name as `%3A` or `%25`. Decode the mount once and
preserve the entire key suffix, including slashes, colons and percent escapes.
In `ls`, that suffix is a literal key prefix. `'key:/objects:'` lists the
whole mounted key space. In a tree destination, a final `/` or `\`
selects an existing directory for `cp`, `mv` or named-file `put`. Replacing
a file and uploading from stdin both require its exact destination.
Browse the read-only recycle view with `ls trash:/` or by changing to
`trash:/` inside the Shell.

### Results and exit status

Commands that support `--json` emit one object with
`result` and `error`. The error is null on success. On failure it contains a
stable `code`, a sanitized `message` and an optional `next_action`. Use
Core's file error codes when available. Host errors distinguish usage
(`usage`), an invalid config (`invalid_config`), concurrent edits
(`config_conflict`), a busy credential (`credential_in_use`), an unavailable
credential (`credential_unavailable`), an incompatible credential destination (`credential_scope_conflict`) and setup that needs user input
(`interaction_required`). A timeout and cancellation report `timeout` and
`cancelled` respectively.

Preserve the result when it contains known effects or partial output. Use a
null result when there is no receipt. Text output shows names as written and
escapes control characters. `stat` shows the address, type and available metadata.
`mount list` shows each path followed by its source and connection. A missing
or unknown connection for a known source reports `invalid_config`. An
omitted build route is listed as unavailable. Local problems include the
cause and next action. An interactive `mount edit` without a path prioritizes
selectable mounts with local problems.

| Operation | JSON result |
| --- | --- |
| `stat` | Core entry with its structured address. |
| `ls` | `items` and a `state` of `complete`, `limited` or `failed`. In the recycle view, navigable mount points have a `path` starting with `trash:/`. Recycled records have optional `recycle.original_path` and `recycle.deleted_at`, and omit the live `address`. |
| `get ADDRESS FILE`, `put`, file `cp`, `mkdir`, `trash`, `rm`, `rmdir` | `effect`. `put` and `cp` can include `destination`. |
| Recursive `cp`, `rm` and `trash` | `effect` and `items` for attempted effects. A native whole-tree operation reports the tree root. Recursive `cp` can include `destination`. |
| `mv` | `source_effect` and `target_effect`, with per-item `items` for a tree execution and `target_removed_effect` if Core reports removal of the prior target. Can include `destination`. |
| `mount list` | `items` containing each saved `at`, `driver` and `driver_available` for a selectable route, plus `connection` when saved and `problem` for local configuration or credential problems. Per-mount problems do not change the listing exit status. |
| `mount add`, `mount edit`, `mount remove`, `export add` | The affected `at` or `listen` and the reported `effect`. A successful `--dry-run` also returns `dry_run: true`, safe preview fields and `pending_checks`. Its `effect` is `unchanged`. |
| `serve --json` | One ready result with `status: "ready"` and `exports`. Each entry reports the protocol, bound address, root, access and whether TLS is enabled. After readiness, failures go to stderr. |

`destination` is the actual mounted address resolved by Core for a write,
copy or move into a directory. Preserve it when a failure also has a receipt.

Interactive reauthorization reports the authorization effect and the affected
mounts in the selected configuration. When an unattended command needs a new
grant, its error directs the caller to the interactive edit.

Effects use Core's `unchanged`, `applied`, `incomplete` and `unknown`
vocabulary. Tree items use `relative_path`, `side`, `phase` and `effect` in
Core receipt order. A failed item uses its stable code as `error` and includes
`error_side` when Core identifies it. An unknown effect requires
reconciliation before retry.

JSON mode is noninteractive. An invocation with redirected input also avoids
prompts. Setup requiring interactive input returns a safe next action. Exit
status is 0 for success, 2 for usage errors and 1 for execution failures.

`get ADDRESS -` reserves stdout for bytes and uses stderr for diagnostics.
Combining it with `--json` is a usage error. A stream may end after delivering
partial bytes. A named download streams to a private temporary file in the
destination directory, closes it and publishes it with a native no-replace
operation. A competing creation is a conflict. If the destination filesystem
cannot support this commit, report the failure and clean up the temporary file.
A caller can explicitly choose stdout to manage its own destination. Once
committed, preserve the applied effect even if cancellation or cleanup fails.

### Process lifecycle

A one-shot invocation that uses configuration reads one snapshot and
constructs each required mount once. Listing a virtual ancestor can involve
descendant mounts. Saved mount listing, help and version construct zero
Drivers.
File commands submit the selected Core operation. File bodies stream
directly, including stdin of unknown length where supported. A Driver may
use native staging under an explicit write policy.

`ls` emits pages incrementally in text and JSON. A positive `--limit` stops
the listing successfully and releases any unconsumed cursor. Report
`complete` on known exhaustion and `limited` when the limit stops further
discovery. Cursors stay in the process. Use Core's default page size unless
the remaining limit is smaller. Each shell listing releases its cursor on exit.
The host supplies positive cursor lifetimes
and finite request and tree-plan budgets. Ordinary commands share those defaults. Measure Driver construction,
provider calls and streaming memory when setting numeric defaults.

An optional `--timeout` requests cancellation of a one-shot operation. A
closed output pipe cancels a download or releases a listing cursor. For
`put -`, cancellation interrupts the host's pending stdin read. The host
owns its read end and waits for the Driver's result and cleanup. Native
cleanup can run beyond the operation deadline.

An undelivered result is an output failure. Report known effects on stderr
when writable and exit 1 after cleanup. If the caller cannot see the effect
of a mutation, it must reconcile the target before retrying.
[Go SIGPIPE behavior](https://pkg.go.dev/os/signal#hdr-SIGPIPE)

## Protocol setup

`mweave export add` guides an operator through choosing a protocol, a root
in the configured mount namespace and client authentication. The wizard
defaults to loopback and read-only access. For scripts,
`mweave export add --from FILE` or `--from -` reads one export record.
Both paths save the same `exports` records as direct configuration.
Saving checks the settings without starting a listener or resolving the
client credential. Use `mweave serve` to start the saved exports in the
foreground. Changes take effect on restart.

Each record has `protocol`, `listen`, `root` and `auth`. It can also set
`access` and protocol-specific fields. `listen` is the local address and
port. `root` selects a directory in the mweave namespace or the exact object
mount path for S3. The listener's `access` limits what its clients can do.
The source's own permissions still apply.

| Protocol | Default listener | Client authentication |
| --- | --- | --- |
| WebDAV (`webdav`) | `127.0.0.1:8787` | Username and password reference |
| JSON HTTP (`http`) | `127.0.0.1:8787` | Bearer token reference |
| SFTP (`sftp`) | `127.0.0.1:2222` | Username and client public key. The SSH host private key identifies the server. |
| FTP/FTPS (`ftp`) | `127.0.0.1:2121` | Username and password reference |
| S3 (`s3`) | `127.0.0.1:9000` | Access key ID and signing secret reference |

Configure a different listener when using multiple protocols on the same
port. `exports[].tls` supplies a certificate and private key where the
protocol uses TLS. The serve receipt uses a Boolean `tls` to report
whether TLS is enabled. SFTP uses SSH keys.

WebDAV presents the directory at its URL root. JSON HTTP clients use its
absolute Core address.
SFTP and FTP present the selected directory as `/`.
The authenticated principal belongs to one export. Core checks every address
against the selected directory or object key space. Directory copy and
move check both endpoints.

The exact export root admits stat and list only. Body access and mutation
apply to descendants according to the export's access policy. The default
`access` is `read`. Explicit `read_write` admits supported mutations
below the root. All directory exports use this rule.

A directory export selects a path relative to one active mount binding.
At startup the path must resolve to a directory. If an external change removes it,
new requests surface the corresponding Core lookup error. If a file
replaces it, metadata may report that kind, list fails with the type
mismatch, and the root body stays inaccessible. A new directory at the
same path can serve fresh requests under the same binding and access
policy. Existing streams and cursors retain Core's lifecycle. The Driver
owns its native root identity. Replacing a filesystem path outside the active
binding does not transfer that binding to a new native root. Changing the
mount binding requires applying a new configuration.

Client credentials use `env` or `file` references separate from outgoing
storage credentials. A relative credential file path in a saved record
resolves against the configuration directory. For the HTTP profiles,
`tls` names a `cert_file` and `key_file` relative to that same directory
or by absolute path. TLS requires version 1.2 or newer. Cleartext listeners
must resolve to a loopback address before binding. A TLS front end can use
a loopback backend if access to it is restricted to trusted local callers.
[RFC 7617](https://www.rfc-editor.org/rfc/rfc7617.html#section-4) · [RFC 6750](https://www.rfc-editor.org/rfc/rfc6750.html#section-5)

| Protocol | Settings and behavior owned by its adapter |
| --- | --- |
| WebDAV | Username and password reference. Map the WebDAV root to the selected tree path. PUT requires Core complete publication. A writable Local mount needs the Driver's explicit staging directory and byte budget for this operation. |
| JSON HTTP | Bearer token reference. Keep the published file routes and absolute tree addresses, with Core restricting access to the selected subtree. |
| SFTP | SSH host private key and client public key. Reads need a bound handle. Uploads need native live editing. Both opens refuse links. |
| FTP | Username and password reference, passive ports and optional explicit TLS. Ordinary STOR uses Core complete publication. |
| S3 | Bucket name, signing region and signing identity mapped to a Core key space. Preserve the original request target and the literal key. |

All exports use Core's file adapters. The [JSON HTTP schema](https://github.com/nostalume/mountweave/blob/main/api/openapi.json)
defines its synchronous routes and wire forms.

For writable WebDAV, omit `create_only` to select a publication mode from the
bound mount's declared capabilities. Set it to `true` to require exclusive
creation, or `false` to require replacement support. In exclusive mode, an
unconditional PUT can create a file or confirm byte-equivalent content at an
existing file. Changed content returns 409. `If-None-Match: *` returns 412
when the target exists. COPY and MOVE require `Overwrite: F` in this mode.
At startup validate the export records and resolve client credentials.
Install each required mount once, check each export directory or object key
binding, and bind
all listeners before reporting readiness or serving requests. A failed
startup closes the listeners and runtime resources acquired by that
attempt. An empty export list is a configuration error. Running exports
keep the startup config snapshot.

With `serve --json`, stdout receives one startup result. On success,
`result.status` is `ready` and `result.exports` lists the protocol,
bound address, root, access policy and whether TLS is active for each
listener. SFTP uses SSH and reports `tls: false`. On failure, the startup
result contains the error.

An interrupt or unexpected listener exit stops acceptance on every listener.
Give active HTTP requests and SSH sessions up to four seconds to finish.
Then cancel remaining work, close connections, and wait for adapters and
Core within a shared five-second shutdown budget. After readiness, listener and cleanup failures go to stderr
and exit with status 1. A successful intentional stop exits 0. Request-level
errors leave the other requests and listeners active.

### S3 multipart contract

The `s3.multipart` object requires `read_write`, a private local
`state_directory`, and a `max_staging_bytes` budget. The host holds a
database lock for that state while the export runs. Manifest and retained
inputs represent one store.
The storage budget counts logical journal bytes, including metadata and
temporary overlap during part replacement. It excludes database overhead
and filesystem allocation. Optional `max_object_bytes` defaults to the
staging budget. Optional `retention_seconds` defaults to 86,400. Each
export allows 1,024 upload records, 32 pending parts and 4,096 retained
inputs. The object limit and `max_put_bytes` also apply when admitting
a single part.

The client can list confirmed parts and resume with the same upload ID
after restart. Keep the same bucket, access key ID and source mount
definition. You can move the listener or rotate its signing secret.
Use a new directory for a different target or signing identity. If an
external SDK profile changes accounts, use a new directory even when
its name stays the same.

Complete streams the selected parts into one Core publication. An
equivalent retry of a confirmed Complete returns its saved receipt.
If the process stopped during publication and the outcome is unknown,
the service retains the parts and reports the upload during startup.
Check the target before retrying or starting a replacement upload.
Abort cancels in-flight part intake and releases its private state after
cleanup. Expired uploads and failed cleanup are revisited on startup
and during quiet periods. Use a client that supports explicit multipart
upload operations. Storage-level upload continuation is separate from
resuming confirmed incoming parts.
