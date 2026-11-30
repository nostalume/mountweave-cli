# Configuration

## Configuration and secrets

The JSON file stores mount and export settings. The CLI updates it when you
explicitly change those settings. mweave rejects unknown fields, duplicate
object keys and unsupported versions. The setup wizard expands presets into
the selected source's settings before saving.

Check the file structure, mount addresses, reference shapes and export scopes
before loading a runtime. Decode and validate native options for the mounts
selected by a command or needed by the exports. `mount list` inspects saved
routes and local credential status without opening a source. An invalid or
missing connection for a known source reports `invalid_config`. A source omitted from the build or a registered connection without an
implementation is shown as unavailable.
CLI edits validate the changed records and the shared structure. A saved definition
can remain valid while a referenced credential or service is temporarily
unavailable.

Resolve saved host filesystem paths against the directory of the actual
configuration file, after following a config symlink. Use that same file
for read and write. For a new file, use its resolved parent directory.
Examples include a Local root, a certificate path and a file-backed secret
reference. Values inside a mount record supplied via `--from` use the
destination configuration directory, including when the record comes from
stdin. Local command-line file operands and interactive path selection use
the invocation's working directory. Resolve an interactive selection before
saving it, and preview the effective path. Provider paths, URLs and literal
keys keep their native interpretation.

Use `"version": 1`, a `mounts` array and optional `exports`. An omitted
export list is empty. A mount record has `at`, `driver`, `options` and an
optional `credential`. The `at` field is the mount path in mweave. The
`driver` field is the source ID shown by the wizard. Supply `connection`
for a named connection, for example `pan123` with `website`, `webdav` or
`open`, or `mediafire` and `tianyipan` with `website`. Omit the key for
an unnamed route such as `local` or direct `webdav`. Source settings live
under `options`. Local omits the credential and takes `options.root`.

Existing records for `alipan`, `baidupan`, `guangyapan`, `pan115` and
`pan123` with no `connection` select Open. The legacy `alipan-web` spelling
selects the Aliyun website route. Interactive setup presents the connections
available in the build and defaults to the first entry.
For example, `{"at":"/files","driver":"local","options":{"root":"./data"}}`
mounts a directory relative to the configuration file. Credentials of kind
`env`, `file` and `profile` take a `ref` naming an environment variable,
protected file or SDK profile. Use `"credential": {"kind": "managed"}` for
an authorization that mweave manages on this machine. The source determines
which credential kinds are available. Pool members that require credentials
use the supported `env`, `file` or `profile` reference for their source.

mweave resolves credentials when a mount opens. A URL containing authorization
material uses a protected reference where the source supports it.

The default file is `%LOCALAPPDATA%\mweave\config.json` on Windows and
`${XDG_CONFIG_HOME:-$HOME/.config}/mweave/config.json` on Linux. Other systems
use `mweave/config.json` under the system's per-user configuration directory.
Use `--config FILE` to select a different file.

The absolute configuration entry path selects a binding table in the
current OS user's local state. Windows compares this path without regard
to case. Each binding identifies the mount by `at`, `driver`,
`connection` and the decoded JSON `options`. Changes to the source, its
connection or its location can require verification and a new binding.
JSON whitespace and object key order preserve the binding. The config can
be copied to another machine, where `mount edit PATH` connects it to that
machine's authorization.

Bindings, authorization records and browser profiles live under the
`credentials` directory in the user's state directory. On Windows this is
`%LOCALAPPDATA%\mweave`, and DPAPI protects authorization records with the
current user's key. On Linux the state directory is
`${XDG_STATE_HOME:-$HOME/.local/state}/mweave`. Private file permissions protect
unencrypted authorization records there.

Write JSON as UTF-8 without a byte-order mark.

At a reference prompt, use `env:DAV_APP_PASSWORD` for an environment variable
you set, or `file:PATH` for a private file containing the credential. You
choose the environment variable name. The service issues its credential.
During editing, accept `keep` to reuse the current reference. Where the prompt
offers `-`, use it to clear an optional reference. Keep credential files outside
mounted or exported directories. Mount references are for the upstream source.
`exports[].auth.credential` is for clients connecting to a local listener.
Use separate references for those recipients. An SDK profile selects upstream
SDK settings. A browser profile stores the local website session.

| Environment variables | Purpose |
| --- | --- |
| `MWEAVE_ALIPAN_APP_ID`, `MWEAVE_115_APP_ID`, `MWEAVE_DROPBOX_APP_KEY` | A nonblank value supplies the provider's application identifier before the wizard prompts for it. |
| `LOCALAPPDATA`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME` | Platform paths for configuration, state and cache. |
| `DAV_APP_PASSWORD`, `MWEAVE_S3_SECRET` | Examples of names you can choose in `env:NAME` references. |
| AWS SDK environment and shared configuration | Used by the S3 source when selecting its default or named SDK profile. |
| `MWEAVE_TEST_*` | Test fixture settings. |

## Changing configuration

Use `mweave mount edit /nas` to change the mount's settings or restore its
connection. A settings edit updates the JSON file. Restoring a managed
connection updates the local binding. Use `mount remove /nas` to remove
the saved mount. Changes must leave export references valid.

In an edit record, omitting the credential keeps the previous credential
setting when the source still accepts it. For a source with optional
credentials, set `"credential": null` in the record or enter `-` in the
wizard to switch to anonymous access. mweave verifies the selected location
before saving this switch. A WebDAV credential applies to the configured
origin and username. Changing that destination requires a different reference.

A CLI writer reads a snapshot, prepares and validates the change, then
acquires the writer lock for the resolved configuration path. Under that
lock it compares the current file with the snapshot and publishes the
complete replacement only if they match. Competing changes report a
conflict. Publication must leave readers with a complete old or new file.
A filesystem that cannot provide the required replacement fails the save
before exposing a partial file. Manual writers must coordinate with CLI
writers to share this guarantee. The schema version identifies the format.
The snapshot identity is used for conflict detection.

Saving reports persisted intent. The next one-shot invocation reads the
saved file. Restart `serve` to load changes to mounts, roots, client
authentication or listeners. Startup reports the loaded snapshot and any
activation failure.

## Editing credentials

| Intent | Interaction and effect |
| --- | --- |
| Change mount settings | Open `mount edit PATH` and review the changes. mweave checks that the connection fits the new settings before using it. |
| Renew authorization for the same account | Choose **Renew authorization** in `mount edit PATH` when offered. mweave verifies the account and scope before replacing the shared local authorization. |
| Connect one mount to a different account | In `mount edit PATH`, choose **Switch authorization**, then select a compatible authorization or set up a new one. Verify the selected account, location and access before saving the local binding. |
| Restore a missing or unreadable managed connection | Open `mount edit PATH` and choose **Reconnect** when offered. Sign in or select an existing compatible authorization when offered. Confirm the verified account and folder if mweave cannot prove the original binding. |

After a website session expires during use, the error can give
`mweave mount edit PATH --reconnect` for the affected mount. That form opens
the edit menu with **Reconnect** selected. Accepting it keeps the saved
mount path and checks the original account and folder. If mweave cannot
prove the original binding, it asks before binding the newly verified
session.

A missing, unreadable or invalid `env:` or `file:` value reports
`credential_unavailable` and identifies the reference to restore. A known
upstream credential rejection gives the reference to update or lets you use
`mount edit PATH` to replace it. For `upstream_access_denied`, check the
selected account's permission for the requested resource and operation at
the service.

Preview and output show safe labels and status. Secret inputs start empty with
an explicit keep or replace choice. The editor never receives the old secret
or treats masked text as an input value. Use provider consent or a no-echo
terminal input for people. Automation uses a prepared SDK profile or an
explicit secret reference, such as one supplied by the deployment environment.
Report inaccessible stores and references. Persistent refresh requires protected
storage that the active owner can update durably.

Pass secrets only to the destination authorized for that reference. On an
endpoint or account change, verify compatibility before sending credentials
for a probe. Present structured and sanitized errors in text, JSON and logs.
Command arguments, saved config, previews and errors exclude raw secrets,
authorization headers and signed URL queries.

mweave saves the verified authorization and its local binding for future use.
Browser consent requires user interaction. File commands and unattended edits
report `interaction_required` with the next action when a new grant is needed.

Dropbox and Google Drive use reusable refresh credentials. Active mounts can share the record.
Only renewal and replacement take the record's writer lock. Reopen the
mount to pick up an updated grant immediately, or let an active mount use
its cached access token until renewal is due.

A CLI-managed rotating grant has one writer by record identity. Acquire
ownership before loading its checkpoint and release it after Driver cleanup.
A busy record returns `credential_in_use` with a safe next action. The
active owner can continue to serve authorized requests. Persist the pending
checkpoint before rotation. A failed or uncertain rotation follows the
provider's reconciliation contract. A known new token that could not be
saved may retry persistence under the same owner. It must never trigger a
second rotation of the old token.

`mount list` checks pending rotation locally. A pending record held by another
process shows `credential_in_use`. A pending record whose lease can be
acquired shows how to reauthorize the affected mount. Confirmed records are
listed without a lock probe.

## Use a prepared record

Scripted setup can pass one CLI-shaped mount or export record from a file.
For example, save the single object below as `webdav-mount.json`:

```json
{
  "at": "/remote",
  "driver": "webdav",
  "options": {"root_url": "https://storage.example/dav/", "username": "alice"},
  "credential": {"kind": "env", "ref": "DAV_APP_PASSWORD"}
}
```

Replace the URL and username, and supply `DAV_APP_PASSWORD` in the invoking
environment. Run `mweave --config demo.json mount add --from webdav-mount.json`
and then `mweave --config demo.json ls /remote --json`. To preview before
saving, add `--dry-run` to `mount add`, `mount edit` or `export add` with
`--from`.

```sh
mweave --config demo.json mount add --from webdav-mount.json --dry-run --json
```

The preview checks the proposed record against the local configuration and
shows its expected location or export root. It lists checks that need runtime
access. It leaves the configuration and saved authorizations untouched and
does not open a source, read a credential value, create Pool metadata or
bind a listener.

Use `--from -` in place
of the filename to read a record from stdin. Read the [results contract](specification.md#results-and-exit-status)
before retrying a failed mutation: a failure can have a partial effect.

A managed mount can be added from a record with `"credential": {"kind": "managed"}`
before its local connection is set up. Use `mount edit PATH` afterward to connect
it on the current machine.

## Restore settings on another machine

Keep the JSON file in dotfiles. On each machine, apply updates to the same
local configuration entry path to keep that machine's compatible connections.
Keep the expected layout for relative paths or render host-specific paths in
the settings file.

1. Restore any keys, private files, environment variables and SDK profiles that
   the settings reference.
2. Run `mweave --config FILE mount list` to find mounts that need a connection.
3. Run `mweave --config FILE mount edit PATH` to reconnect one mount. Omit
   `PATH` to select it by number. Reuse a compatible authorization when offered
   or sign in again.

Keep the authorization records, local bindings and browser profiles outside
dotfiles. Reconnecting stores those records on the current machine. Reapplying
the same settings preserves them. If the source, endpoint, configured account,
folder or access scope changes, mweave checks whether the saved authorization
still fits.

The list checks local references without contacting a service. It checks the
presence of credential files, usable environment values, managed records and
website profiles. Access through an SDK profile and remote authorization
acceptance are verified during use. To check one restored folder,
run `mweave --config FILE ls /cloud --limit 1`, replacing `/cloud` with
the mount name. For an object store, use `ls key:/cloud: --limit 1` with
the same config. To restore an export, start `serve` and connect with
its client.

Keep caches and staging directories outside the settings backup. Restore Pool
metadata with its matching member data. To resume S3 multipart work, restore
the multipart state and its staged input together. See the
[Pool settings](sources.md#pool-mounts) and
[multipart recovery](specification.md#resume-s3-multipart-uploads).
