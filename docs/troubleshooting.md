# Troubleshooting

[User guide](../README.md)

Start with `mweave mount list` for the saved route and local credential
status. Use `mweave ls PATH --limit 1` to test an actual connection. Pass
the same `--config FILE` to both commands if you use a custom file.

| Symptom or error | What to do |
| --- | --- |
| `interaction_required` or an expired website session | Run the edit command printed by mweave in a terminal. For website recovery, use `mweave mount edit PATH --reconnect`. Select the original account and folder to keep the same mount. |
| `credential_unavailable` for `env:` or `file:` | Set the indicated variable in the process that needs it or fill the private file at the displayed path. Use `mount edit PATH` to change or complete a mount reference. A missing export credential prevents `serve` from starting any listener. |
| A managed authorization is missing after moving settings | Run `mount edit PATH` and reuse an available authorization or sign in. Review the account and location before confirming. |
| `credential_in_use` or `pool_in_use` | Use the export that already has the connection, or stop the process holding it before reopening or editing the mount. |
| `upstream_access_denied` | Check the account's permissions for the requested folder, file and operation at the service. A readable directory can still deny a download or upload. |
| `invalid_config` or unavailable source | For a known source, correct the connection in the record or edit it with `mount edit PATH --from FILE`. Use `mount add --help` to check the sources and routes available in your build. |
| `config_conflict` | Reload the current settings and check the mount name and existing exports before retrying. |
| `listener_failed` | Check that the address is available. Use a separate port for each export, then restart `serve`. |
| A listener is ready but a client gets an authentication error | Check that the client uses the selected protocol and export credentials. For JSON HTTP use a Bearer token. For SFTP use the client private key matching the public key on the export. |
| `unsupported_operation` | Check the operations available to the source and route. Use the service's recycle bin for recovery where the mount only supports browsing or recycling. |
| A file mutation returns `incomplete` or `unknown` | List the parent or inspect the destination before retrying. For a copy or move, check both ends and any reported destination. `unchanged` means the reported operation left its target unchanged. |

[Credential setup and migration](configuration.md) ·
[Source requirements](sources.md) · [Export examples](exports.md)
