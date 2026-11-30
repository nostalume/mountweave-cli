# Changelog

## Unreleased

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
