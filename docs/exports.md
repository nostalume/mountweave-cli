# Serve your storage

[User guide](../README.md)

An export lets clients read or change files under a selected mount. Set it
up with `mweave export add`, then start it with `mweave serve`. The wizard
defaults to loopback and read-only access. The source must also allow the
operation requested by the client.

| Protocol | Default listen address | Client credential |
| --- | --- | --- |
| [WebDAV](#webdav) | `127.0.0.1:8787` | Username and password |
| [JSON HTTP](#json-http) | `127.0.0.1:8787` | Bearer token |
| [SFTP](#sftp) | `127.0.0.1:2222` | Username and SSH key |
| [FTP or FTPS](#ftpftps) | `127.0.0.1:2121` | Username and password |
| [S3](#s3) | `127.0.0.1:9000` | Access key ID and signing secret |

The examples assume `demo.json` has the `/files` mount with `sample.txt`
created in [Mount a folder](../README.md#mount-a-folder). The S3 example uses
a separate object mount. Each JSON example is one export record. Save the
example as `export.json` beside `demo.json` and run these commands.

```sh
mweave --config demo.json export add --from export.json
mweave --config demo.json serve
```

Wait for readiness, then run the client command in a second terminal. Use
`curl.exe` in Windows PowerShell. Stop `serve` with Ctrl+C. Set a unique
`listen` address and port for each export. To try a record on its own, use a
copy of the original settings beside `demo.json`. Already saved exports
start together. Settings changes take effect when you restart the server.

Keep client credentials and key files outside the mounted data. Paths below
are relative to `demo.json`. The examples use loopback. For a network
listener, use SSH for SFTP or add
`"tls":{"cert_file":"cert.pem","key_file":"key.pem"}` and use the corresponding
secure client mode. Keep the TLS private key private. Plaintext listeners
must use loopback. [Credential settings](configuration.md#configuration-and-secrets)

## WebDAV

Create a private file named `webdav-password.txt` with one password. Use
this export to read `/files` with WebDAV.

```json
{
  "protocol": "webdav",
  "listen": "127.0.0.1:8787",
  "root": "/files",
  "auth": {
    "username": "reader",
    "credential": {"kind": "file", "ref": "webdav-password.txt"}
  }
}
```

Connect your WebDAV client to `http://127.0.0.1:8787/` or run the command
below and supply the password when prompted.

```sh
curl --fail --user reader http://127.0.0.1:8787/sample.txt
```

The output is the sample contents. Use an `https://` URL when TLS is set.

WebDAV can also export a Pool, for example with
`"root":"/pool/backup/books"`. Use the same root in S3 to reach the same
files. With `"access":"read_write"`, this view supports file uploads,
exact file deletion and directory creation. Create directories through
WebDAV before writing to them, or use an existing zero-byte directory
marker from S3. A directory inferred solely from its child keys is
browseable. WebDAV reports an error if a key and a directory share a name.
Pool WebDAV does not support collection deletion, COPY or MOVE.

### Serve a second WebDAV export

If Rustic already uses `127.0.0.1:8787`, leave that export in place. Mount
BlueDisk at `/books`, run `mweave export add` again and select WebDAV with
root `/books` and listen address `127.0.0.1:8790`. Give the new export its
own client username and password reference.

Use the same settings file for both exports. When Rustic is idle, stop and
restart `mweave serve`. Connect the second client to `http://127.0.0.1:8790/`.
Rustic keeps its existing address and credentials.

## JSON HTTP

Create a private file named `http-token.txt` with a token you choose.
In a second private file named `http-client-header.txt`, put one line
with `Authorization: Bearer ` followed by the same token.

```json
{
  "protocol": "http",
  "listen": "127.0.0.1:8788",
  "root": "/files",
  "auth": {"credential": {"kind": "file", "ref": "http-token.txt"}}
}
```

Send an authenticated GET. The `path` is the absolute path in mweave.

```sh
curl --fail --header '@http-client-header.txt' --get --data-urlencode 'path=/files/sample.txt' http://127.0.0.1:8788/api/v1/fs/content
```

The response contains the raw file bytes. Use an `https://` URL when TLS is
set.

## SFTP

Generate a dedicated SSH host key. Leave its passphrase empty so the server
can load it at startup. A client may use a separate existing key, or create
one for this example.

```sh
ssh-keygen -t ed25519 -f ./host_ed25519
ssh-keygen -t ed25519 -f ./client_ed25519
```

The server uses `host_ed25519` to identify itself and `client_ed25519.pub`
to authorize the client.

```json
{
  "protocol": "sftp",
  "listen": "127.0.0.1:2222",
  "root": "/files",
  "host_key_file": "host_ed25519",
  "auth": {"username": "reader", "public_key_file": "client_ed25519.pub"}
}
```

Use `ssh-keygen -lf ./host_ed25519.pub` to check the server fingerprint on
first connection.

```sh
sftp -P 2222 -i ./client_ed25519 reader@127.0.0.1
```

In the SFTP prompt, run `ls`, `get sample.txt sftp-copy.txt` and `exit`.
The copy contains the sample bytes. For writes, the source must support
live file editing. An interrupted upload can leave partial data.

## FTP/FTPS

Create a private file named `ftp-password.txt` with one password.

```json
{
  "protocol": "ftp",
  "listen": "127.0.0.1:2121",
  "root": "/files",
  "auth": {
    "username": "reader",
    "credential": {"kind": "file", "ref": "ftp-password.txt"}
  }
}
```

Use passive mode and enter the password when prompted.

```sh
curl --fail --user reader ftp://127.0.0.1:2121/sample.txt
```

The output is the sample contents. To use explicit FTPS, add the `tls`
fields and pass `--ssl-reqd` with the `ftp://` URL. Choose a client that
can resume the control connection's TLS session on data connections.
When configuring a firewall, `"passive_ports":{"first":41000,"last":41031}`
sets the inclusive data-port range.

## S3

First mount a bucket or container at `/objects`. Verify that
`mweave --config demo.json ls 'key:/objects:' --limit 1` can list it.
Create a private file `s3-client-secret.txt` with a signing secret for the
export. Keep it separate from the object mount's own credential.
[S3-compatible storage](sources.md#s3-compatible-storage)

```json
{
  "protocol": "s3",
  "listen": "127.0.0.1:9000",
  "root": "/objects",
  "auth": {
    "access_key_id": "mweave-client",
    "credential": {"kind": "file", "ref": "s3-client-secret.txt"}
  },
  "s3": {"bucket": "files", "region": "us-east-1"}
}
```

Configure the client with endpoint `http://127.0.0.1:9000`, path-style
addressing, region `us-east-1`, access key ID `mweave-client` and the secret
from the file. For AWS CLI, set `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY` for the current client session, and use this command.

```sh
aws --endpoint-url http://127.0.0.1:9000 --region us-east-1 s3api list-objects-v2 --bucket files
```

The returned keys are relative to the export root. For example, export
`/pool/backup/books` to see `notes.txt` for the Pool key
`backup/books/notes.txt`. Use an `https://` endpoint when TLS is set.

For a client that deletes unversioned objects, add `"access":"read_write"`
to the export and `"unversioned_delete":true` under `s3`. The source must
support permanent object removal. This setting applies to [Pool mounts](sources.md#pool-mounts)
and other unversioned object sources.

Use HTTPS for Rustic's `opendal:s3` backend, which may sign requests without
a payload digest. If the server certificate uses a private CA, set
`http-cacert` to its certificate in Rustic's repository options.

### Resume S3 multipart uploads

For clients that upload in parts, set export access to `read_write` and add
`multipart` inside the `s3` settings. This record allows up to 10 GiB of staging.

```json
{
  "bucket": "files",
  "region": "us-east-1",
  "multipart": {
    "state_directory": "private/s3-files",
    "max_staging_bytes": 10737418240
  }
}
```

Use a private local directory outside mounted storage. The byte budget
bounds staged parts. The mount must support complete uploads. Back up the
state directory and staged parts together with the server stopped. To
resume, keep the same bucket, access key ID, export root and object mount settings.
The client lists completed parts and resumes with the same upload ID.
If startup reports an uncertain upload, check the object before retrying.

## Use WebDAV with Rustic

Set the repository to `opendal:webdav` in Rustic, with the loopback endpoint
and WebDAV username. Set `OPENDAL_PASSWORD` for the client password and
configure the Rustic repository encryption password separately. A read-only
export supports recovery from an existing repository.

For backups to Aliyun Drive, enable writes on the website mount. Export the
existing repository folder with read/write access, even when the mount
covers the entire resource drive. WebDAV selects create-only publication
for this mount. Configure `connections = "1"` in Rustic. An upload creates
a file or confirms a retry containing identical bytes. An occupied path with
different bytes returns HTTP 409.
[Aliyun Drive website setup](sources.md#connect-aliyun-drive-through-the-website)
