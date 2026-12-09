# Configuration

[User guide](../README.md)

## Configuration and secrets

The configuration file records the sources you mount and the protocols you
serve. The setup commands save it as JSON. Add `--config FILE` to choose
another settings file. The default depends on the operating system.

| System | Default settings file |
| --- | --- |
| Windows | `%LOCALAPPDATA%\mweave\config.json` |
| Linux | `${XDG_CONFIG_HOME:-$HOME/.config}/mweave/config.json` |

Keep the settings file in dotfiles if it contains only public settings and
references. Authorizations and website sessions managed by mweave are local
to the current user and machine. Back up secrets by their own secure method.
Keep credential files outside any mounted or exported directory.

| Reference | In a record | What to provide |
| --- | --- | --- |
| `env:NAME` | `{"kind":"env","ref":"NAME"}` | An environment variable in the process that runs mweave. You choose its name. |
| `file:PATH` | `{"kind":"file","ref":"PATH"}` | A private file containing the credential the service issued. |
| SDK profile, where offered | `{"kind":"profile","ref":"NAME"}` | The name from your SDK settings. |
| Sign in or reuse authorization, where offered | `{"kind":"managed"}` | A grant or website session set up on this machine. Connect it with `mount edit PATH` when needed. |

A mount credential authorizes mweave at an upstream service. An export
credential authorizes clients connecting to mweave. Use separate references.

Where setup offers a default in the **Credential location** menu, press
Enter to use that file. To choose a different file or an environment
variable, enter just the path or variable name. If the file is missing, you can
enter the credential without echo to create the file, or save the reference
for later. Set a missing environment variable separately. The review shows
the file's resolved location, and the settings record stores the reference.
A file created by the wizard contains a private, portable plaintext
credential. To track it with dotfiles, encrypt it with your dotfiles tool.

Write settings in UTF-8 without a byte-order mark. Use `"version":1`,
a `mounts` array and optional `exports`. A mount record has `at`, `driver`,
`options` and an optional `credential`. Add `connection` to select a named
route, such as `pan123` with `website`. Find fields and connections in
[Storage sources](sources.md#source-options). Use `mweave mount add --help`
to see routes in your build. Existing records for `alipan`, `baidupan`,
`guangyapan`, `pan115` and `pan123` without `connection` select their Open
route. The older `alipan-web` name still selects the Aliyun website route.

Relative local paths stored in settings resolve beside the destination settings
file, including the target of a settings symlink. This applies to paths entered
in the wizard, supplied as fields inside a `--from` record, or edited in JSON.
For example, a Local root of `data` selects `data/` beside the settings file, and
a saved `file:backup.txt` reference reads `backup.txt` from that same directory.
An absolute path selects its specified location. For a new Local mount, the
wizard offers the absolute path of your current directory as the default.

Local command operands and files read only during setup resolve from your
current working directory. This includes the record file named by `--from`
and the local source or destination of `put` or `get`. Remote paths, URLs
and object keys follow the rules of their source.

A saved 123 Open application authorization remembers the secret file's
location from setup so it can renew from any working directory.

## Changing configuration

Use `mweave mount list` to look at saved mounts and local credential status.
This check takes no connection to the storage service. Browse with
`mweave ls PATH` to check actual access.

Use `mweave mount edit /nas` to edit one mount. Omit the path to select it from
a list. Use `mweave mount remove /nas` to remove the saved mount after
detaching any export that uses it. Restart a running `serve` session to load
changed settings. If a concurrent edit causes a conflict, review the current
file before retrying.

## Editing credentials

Open `mweave mount edit PATH` to see actions supported by the source.

| Intent | Action |
| --- | --- |
| Restore a missing managed connection | Choose **Reconnect** if offered. Sign in or select an existing authorization and review the account and location. |
| Renew a grant for the same account | Choose **Renew authorization** if offered. mweave verifies the account and access before updating the grant. |
| Use a different account for one mount | Choose **Switch authorization** and review the new account, location and access. |
| Keep or change a reference | Accept the current reference or choose another file or environment variable. Update an existing password file with the tool that manages it. A missing file can be filled in during setup. For anonymous access, use `-` where offered or `"credential": null` in a replacement record. |

An edit record without `credential` keeps the existing setting when the source
still accepts it. On website session expiry, use the command printed by the
failure, typically `mweave mount edit PATH --reconnect`. It selects
**Reconnect** and preserves the mount path. [Troubleshooting](troubleshooting.md)

## Use a prepared record

For unattended setup, save one complete JSON record per file. This mount
record uses a WebDAV app password from the process environment.

```json
{
  "at": "/remote",
  "driver": "webdav",
  "options": {"root_url": "https://storage.example/dav/", "username": "alice"},
  "credential": {"kind": "env", "ref": "DAV_APP_PASSWORD"}
}
```

Replace the URL and username, set `DAV_APP_PASSWORD`, and save the record as
`webdav-mount.json`. Preview it first. The preview checks the local record and
lists checks that still require the source or the listener. It leaves settings
and credentials untouched.

```sh
mweave --config demo.json mount add --from webdav-mount.json --dry-run --json
mweave --config demo.json mount add --from webdav-mount.json
mweave --config demo.json ls /remote --limit 1
```

Use `--from -` to read a record from stdin. Use the same preview flag with
`mount edit PATH --from FILE` and `export add --from FILE`. A prepared managed
mount can be saved before authorization. Run `mount edit PATH` in a terminal
to connect it. [Export records](exports.md)

## Restore settings on another machine

1. Copy the JSON settings to the desired location. Keep any relative folder
   layout or supply the paths for the new machine.
2. Restore credential files, environment variables, SSH keys and named SDK
   profiles that those settings reference.
3. Run `mweave --config FILE mount list`. Run
   `mweave --config FILE mount edit PATH` for any managed mount that needs
   authorization, then reuse a compatible local grant or sign in.
4. Use `mweave --config FILE ls PATH --limit 1` to check a folder, or
   `mweave --config FILE ls key:/objects: --limit 1` for an object mount
   named `/objects`. When restoring exports, run `serve` and try one client
   request. [Client checks](exports.md)

Keep using the same local settings file path to reuse compatible local
authorizations when syncing settings again. A changed source, account or
folder can require another review. Keep caches outside the backup. Treat
[Pool index backups](sources.md#pool-mounts) and
[S3 upload state](exports.md#resume-s3-multipart-uploads) as separate data.
