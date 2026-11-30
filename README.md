# Mountweave CLI

`mweave` gives local folders, cloud drives, network shares and object storage
a single set of file commands. You can use the same storage from a script or
share it over a standard protocol.

## Install

Published binaries support Windows and Linux on x86-64. The installers select
the latest stable release. Scoop and Nix use the version in their package
metadata. This guide follows the commands in the current source tree. To check
your build, run `mweave version` and `mweave COMMAND --help`.

### Windows

With Scoop installed, run these commands in PowerShell.

```powershell
scoop bucket add mweave https://github.com/nostalume/mountweave-cli
scoop install mweave/mweave
mweave version
```

To install without Scoop, download and run the PowerShell installer.

```powershell
Invoke-WebRequest -UseBasicParsing 'https://github.com/nostalume/mountweave-cli/releases/latest/download/install.ps1' -OutFile install.ps1
.\install.ps1
mweave version
```

### Linux

With Nix and flakes enabled, add the package to your profile.

```sh
nix profile add github:nostalume/mountweave-cli#mweave
mweave version
```

To install without Nix, download and run the POSIX installer.

```sh
curl -fL https://github.com/nostalume/mountweave-cli/releases/latest/download/install.sh -o install.sh
sh ./install.sh
mweave version
```

The installers print the destination and any `PATH` setup. To pin a release
or choose a directory, use `--version TAG` or `--bin-dir DIR` on Linux and
`-Version TAG` or `-BinDir DIR` on Windows. You can also download an archive,
check its hash against the release's `SHA256SUMS`, and extract the executable.
[Release archives](https://github.com/nostalume/mountweave-cli/releases)

## Mount a folder

In a new working directory, create `data/` and save a short `sample.txt`
inside it. Run the first command in a terminal. Choose `local`, enter `data`
at the **Local directory** prompt, and confirm the preview.

```sh
mweave --config demo.json mount add /files
mweave --config demo.json ls /files
mweave --config demo.json get /files/sample.txt copy.txt
```

`/files` names the mount inside mweave. `ls` lists `sample.txt`. `copy.txt` contains its bytes. Use another output name
if the file already exists.
For a cloud account, run `mweave mount add /cloud` and choose the route that
matches your credentials. [Storage sources](docs/sources.md)

Run `mweave mount add` without a path to choose the source first and supply the
mount path when prompted. Enter a listed option by number or name. Use
`mweave mount list` to check saved mounts, and `mweave mount edit PATH` to
change or reconnect one.

## Reuse connections

Use `mweave --config demo.json shell /files` to keep connections open while
working with multiple files. Inside the shell, try `ls`, `stat sample.txt`,
`get sample.txt shell-copy.txt`, and `exit`. Use `cd` to change the mounted
directory. Ctrl+C cancels the current command.

Use one-shot commands for scripts and pipes. End a destination with `/` to
place a file in an existing directory and get its resulting path, for example
`mweave mv /cloud/report.pdf /cloud/archive/`. Use `trash` to recycle and
`rm` to delete permanently, where the source supports the requested effect.
`rm -r` asks for confirmation before deleting a tree. Use `ls trash:/` and
`ls trash:/cloud` to find and browse supported recycle bins.

## Share the mount

Run `mweave --config demo.json export add` to choose the client protocol and
configure its access. Then run `mweave --config demo.json serve` and wait for
readiness before connecting a client. Stop with Ctrl+C.

- [WebDAV](docs/exports.md#webdav) for file clients and backup tools
- [JSON HTTP](docs/exports.md#json-http) for HTTP clients and scripts
- [SFTP](docs/exports.md#sftp) with SSH keys
- [FTP or FTPS](docs/exports.md#ftpftps) for compatible transfer clients
- [S3](docs/exports.md#s3) for clients that use object keys

## Configure and recover

- [Configuration](docs/configuration.md) covers default paths, private
  credentials, scripted setup, previews and moving your settings.
- [Troubleshooting](docs/troubleshooting.md) covers expired sessions,
  permissions, configuration errors and listener failures.

[Contributing](CONTRIBUTING.md) · [MIT license](LICENSE)
