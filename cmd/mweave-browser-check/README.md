# Browser cloud checks

This contributor tool records evidence from a cloud storage website. Run it
from the CLI checkout with a compatible Chromium-based browser. Start with
a generated sample so the report can distinguish headers from file bytes.

```sh
go run ./cmd/mweave-browser-check -sample https://drive.uc.cn/
```

Upload the generated ZIP to a test folder, then follow the download route.
Press Enter to mark an action and enter `q` to finish. Remove the uploaded
copy when done. The tool removes the generated local ZIP on exit. If the
website opens another tab, follow it to the final download.

## Modes and session

Choose one guided mode or omit the mode to observe normal website activity.

| Option | Workflow |
| --- | --- |
| `-download` | Compare routes for the same file you own. Follow each route to an outcome, then press Enter to mark it. The prompt offers optional numbered outcome labels. |
| `-sample` | Generate a ZIP, upload it, and check which download responses match it. |
| `-sample-file PATH` | Verify a previously uploaded test ZIP against the corresponding local file, up to 64 KiB. |
| `-changes` | Use disposable ZIPs and a generated folder to test upload, rename, move, or delete. This mode uses the same window for sign-in and observation. Press Enter when the files appear. Press Enter again after checking results to finish and save. |

Each mode starts observation before navigating in the observation window.
In `-changes`, opening and sign-in events retain anonymous evidence. Detailed
capture starts once you confirm that the files are visible. Bodies from
earlier requests stay out of the detailed report even if the response arrives
after confirmation.

On first use outside `-changes`, sign in to the separate window, close it,
then confirm at the terminal. Later runs open the dedicated profile for
that HTTPS origin. Use `-signin` to reopen the sign-in step, `-fresh` for
a disposable profile, or `-restore-session` to retain session cookies
through the browser's native restore without reopening the old page.
The probe uses its own profiles, separate from production mounts and reports.
Its browser lifecycle is shared with the production host.

## Interpret the report

Prompts and summaries go to stderr. At an interactive terminal the tool
saves anonymous JSON in `mweave-browser-check/reports` under the user cache
directory and prints its path. Redirect stdout for anonymous JSON or pass
`-report-dir` to save locally. Close all observed tabs or press Ctrl+C to
finish passive observation. `finish` records the terminal reason, including
a disconnect or unavailable related-tab state.

- `login` distinguishes an existing profile, user-reported sign-in, and
  user confirmation that files appeared. The probe reports `account` as
  `unverified`. `access_signals` can record an observed same-origin 401,
  403, or 429. Verifying the account requires a separate provider check.
- `opening` and `observations` group requests and outcomes while capture
  runs continuously. Late responses and redirects can stay with their
  originating request. Request numbers are local to an observation.
  `truncated` marks discarded events.
- The probe follows up to eight related tabs at a time using opener links.
  Closing the first tab leaves other tracked tabs observable. `new_tab_attached`
  means the recorder started listening. A tab's first navigation can precede
  attachment. `new_tab_unobserved` records an attachment failure or limit.
  `external_protocol_requested` records a navigation request. Unrelated tabs
  and separate cross-site frame targets are outside the capture.
- `download_evidence` separates `attachment_headers`,
  `sample_bytes_matched`, `sample_bytes_mismatched`,
  `probe_interrupted`, and `insufficient_byte_evidence`. Browser download
  events are recorded separately. `download_saving: "blocked"` describes
  the local save policy. A canceled transfer alone has no byte verdict.

Sample comparison checks eligible full responses. For a selected attachment,
the probe matches its filename and any declared length, then verifies the
exact byte count, EOF, and digest. The browser may report cancellation
after the probe consumes the stream. A range response contributes range
evidence. Byte checks are bounded, and old browser bodies can be evicted.
An exact match whose anonymous request was lost appears in
`unlinked_sample_checks`. Filenames, digests, and bytes are omitted from
the comparison receipt.

## Inspect private details

```sh
go run ./cmd/mweave-browser-check -details site https://drive.uc.cn/
```

`-details` accepts `site` and comma-separated HTTPS origins. Choose the
entry and API origins whose receipts you need. The private file is saved
under `mweave-browser-check-details` in the user cache directory unless
overridden by `-report-dir`. `-changes` enables detail capture for the
entry origin by default.

For selected origins, the report can include sanitized endpoints, small
Fetch or XHR bodies up to 16 KiB, operation forms, sanitized script
locations, and task receipts. Login, token, and session bodies are excluded.
Task numbers link consistent IDs within one report. Use anonymous output
when sharing. A private report can contain account and file metadata.

## Verify file effects

Check the starting state, perform one action, then refresh or reopen and
check the same file. An accepted task or a visible success notice is a
separate observation from the resulting state.

- For deletion, check the original folder and the recycle bin.
- For rename or move, check the old and new paths. Compare native file IDs
  locally when the service supplies them.
- For upload, read the file back and compare it with the original.
- For download, compare the sample bytes or independently check the
  downloaded file.

The optional 115 developer overlay can emit `file_effects` for single-file
changes on `f.115.com` in passive or file-change mode. Its confirmations
come from fresh directory receipts in the same page session. The ordinary
build leaves this field absent.

## Closed fixtures

Use the [developer build instructions](../../CONTRIBUTING.md#build-and-test-locally)
to select the workspace or independent dependency graph. Point
`MWEAVE_TEST_BROWSER` at an installed compatible browser executable to
exercise real browser paths. For example, with Edge installed in the
standard Windows location, use PowerShell.

```powershell
$env:MWEAVE_TEST_BROWSER = Join-Path "${env:ProgramFiles(x86)}" 'Microsoft\Edge\Application\msedge.exe'
go test -mod=readonly -count=1 -v ./cmd/mweave-browser-check ./internal/website
```

The browser checks use local pages and temporary profiles. Inspect verbose
output for skipped tests. On Windows, `TestBrowserProcessCleanup` observes
the dedicated browser and its descendant handles after cancellation or
disconnect. `TestRelatedTabNetwork` exercises a continued download after
the entry tab closes. `TestDiagnosticCapture` checks detail isolation, and
`TestRestoreSessionCookiesWithoutOldTab` checks session restore.
