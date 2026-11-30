# Changelog

## Unreleased

### Functionality and usability

- Show the effective source location and access in the mount review, including Baidu Netdisk, 115 and Guangya Open.
- Keep mount and credential updates tied to the configuration snapshot the user reviewed.
- Fix the Windows S3 multipart restart fixture. Each server process binds system-assigned ports and reports the bound addresses. The fixture still checks staging recovery, publication and the manifest lock during shutdown.

### Configuration and interaction consistency

- Show invalid or missing named connections in `mount list` with a correction step. Report unavailable sources separately.
- Share option validation with command help. Use one `--from` description for mount and export records. Show file operands and applicable flags in the interactive shell.
- Align the seven managed authorization flows and the five export setup flows. Clarify source location, local listen address, export root and credential recipients.
- Make the four browser-check modes mutually exclusive and document report locations, detail capture and evidence labels.

### Compatibility

- Configuration remains version 1. Existing connection aliases and credential reference formats remain readable. A known source with a named-only connection requires that connection in its saved record.
- Options outside the selected command or shell scope now return a usage error.
- Standalone builds use published Mountweave Core v0.5.0. Pool is opt-in via `mweave_pool`. Release installers target Linux and Windows x86-64.
