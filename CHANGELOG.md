# Changelog

## v0.8.1

- Shell help explains how to type `exit` to return to the terminal. The same
  hint appears in `mweave shell --help`.

## v0.8.0

- Enter a mount or export password directly in setup. The wizard can save it
  without echo to a private file and record its `file:` reference. Existing
  password files can still be updated through the tool that manages them.
- Protect TLS and SFTP private keys with the same Local mount path checks as
  credential files. Move any such files outside the mounted directory and
  update their paths before starting an export.
- Reduce repeated credential checks, path lookups and startup probes when
  sources or exports share configuration. Export permissions are checked for
  each listener.
- Use Mountweave Core v0.8.1 and Pool v0.4.1. Pool is available in source builds
  with the `mweave_pool` build tag.

## v0.7.0

- Add BlueDisk and Qicai Cloud WebDAV presets. Each uses the address and
  credentials issued by the provider.
- The optional Pool now stores files as object keys and keeps catalog
  records on two independent members. Use ordinary file commands and serve
  the same files through WebDAV or S3, including exports scoped to a folder.
  The release archives contain the default build. Enable the Pool when
  building from source with the `mweave_pool` build tag.
- A Pool from the earlier tree format needs a separate migration. Read it
  with the earlier binary, copy its files to a new Pool with separate roots,
  and verify the copy. See [Pool setup and migration](docs/sources.md#pool-mounts).
- S3 exports can explicitly allow unversioned object deletion when the
  mounted source supports permanent removal.
- Use separate listen ports to serve multiple WebDAV exports from one
  process. See [how to keep a backup export alongside a second WebDAV export](docs/exports.md#serve-a-second-webdav-export).
- Standalone builds use Mountweave Core v0.8.0 and Pool module v0.4.0.

## v0.6.0

- WebDAV chooses its write policy from the mounted source. A writable Aliyun
  Drive website mount supports exclusive file creation from the whole-drive
  root, with staging recovery for confirmed abandoned files.
- Quark website mounts support downloads, byte ranges and single-file recycling.
  WebDAV exports from this route use read-only access.
- Relative credential file references in saved settings resolve from the
  configuration directory. Check any reference that previously depended on the
  working directory.
- Standalone builds require Mountweave Core and the Aliyun Drive module v0.7.0.

## v0.5.0

### Mount setup

- Show the location and access in the mount review, including Baidu Netdisk,
  115 and Guangya Open.
- Preserve the mount path when reconnecting. Website recovery with
  `--reconnect` opens the edit menu with Reconnect selected.
- Report invalid connection names, unavailable sources and credential
  problems separately in `mount list`.
- Preview prepared mount and export records with `--from` and `--dry-run`.
  The preview lists pending checks and leaves settings untouched.
- Use consistent names for source locations, authorization, export roots
  and client credentials. Show applicable arguments in interactive shell help.

### Developer tooling

- Start browser-check recording before navigation and keep following related
  tabs after the first tab closes. Reports distinguish attachment headers,
  verified sample bytes, probe interruptions and incomplete evidence.
- Rearrange the guides around the CLI README for users and CONTRIBUTING
  for developers. Include a working example for each of the five exports.

### Compatibility

- Configuration remains version 1. Existing connection aliases and
  credential references remain readable. A source with only named
  connections requires one in its record.
- Options outside the selected command or shell scope return a usage error.
- Standalone builds select Mountweave Core v0.6.0 and coordinated module
  versions. Quark CDP is maintained in the Core source tree. Pool builds
  opt in with `mweave_pool`.
