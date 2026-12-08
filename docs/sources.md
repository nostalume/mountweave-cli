# Storage sources

[User guide](../README.md)

Choose a source in `mweave mount add PATH` or use its `driver` value in a saved
record. `mweave mount add --help` lists the sources available in your build.
The routes and file operations below follow the current source tree.
Location, account permissions and the chosen route determine the operations
you can use. Managed authorizations and saved website sessions require Windows
or Linux. [Configuration](configuration.md)

## Cloud authorization

Choose a route based on what you already have.

| What you have | Route and what to prepare |
| --- | --- |
| An ordinary account | Use website sign-in for the [supported drives](#browser-based-file-access), or account consent for [Weiyun](#connect-tencent-weiyun). The wizard keeps the resulting authorization. |
| Server or app credentials | Use a [WebDAV preset](#webdav-presets) if the service has issued your account a collection and app password. For WebDAV, SFTP, FTP and SMB, get the address and sign-in details from the service or server administrator. |
| Your own OAuth client | Create a client for personal use in [Dropbox](#connect-dropbox) or [Google Drive](#connect-google-drive). |
| A provider-approved application | Use the settings issued for [Aliyun Drive Open](#connect-aliyun-drive-open), [115 Open](#connect-115-open) or [123 Open](#connect-123-open). For [Microsoft Graph](#connect-microsoft-graph) or enterprise sources, check your organization's access policy. |
| A provider token or API key | Choose the token reference option where offered. Obtain a credential for the selected account or space with the permissions you need. See [drive and team integrations](#drive-and-team-integrations) for service-specific inputs. |
| An S3 bucket and credentials | Use [S3-compatible storage](#s3-compatible-storage) with credentials issued for that bucket, normally through the AWS SDK credential chain or a named profile. |

Run `mweave mount add /cloud` and choose the service. Start sign-in, reuse a
saved authorization or supply a credential reference where offered. For website
sign-in, close the window when your files appear and confirm in the terminal.
Choose the authorized location and save. Use `ls /cloud` for a mounted folder
or `ls key:/cloud:` for an object mount to check access.

### Managed authorization

| Source connection | Prepare |
| --- | --- |
| Aliyun Drive Open | Approved App ID and access to the mobile app for the authorization scan. |
| 115 Open | Approved App ID and access to the 115 app for the authorization scan. |
| 123 Open | Client ID and a reference to its Client Secret. |
| Microsoft Graph | Application (client) ID, directory (tenant) ID and access to the device sign-in page. |
| Dropbox | App key and access to the browser consent page. |
| Google Drive | Desktop OAuth client settings and access to the browser consent page. |
| Tencent Weiyun | Access to the browser consent page for the intended account. |

Where offered, **Use an access token reference** loads a provider-issued
token through a [protected reference](configuration.md#configuration-and-secrets).
A client secret authenticates an application at its token server. An access
token authorizes file requests. Application and folder IDs select an object or
an application.

### Find setup values

| Setting | Where to find it |
| --- | --- |
| Mount path | Choose an address in mweave, such as `/cloud`. |
| Server or collection address | Use the wizard's preset or the address from the service or administrator. A file share link cannot substitute for a WebDAV collection URL. |
| Application ID or client settings | Use the provider's registered application or ask the organization that owns it. A client ID and a client secret are separate values. |
| Password, access token or profile | Sign in when supported, or supply an [existing reference](configuration.md#configuration-and-secrets) from the service or administrator. |
| Drive, collection, bucket or folder | Choose the space or path, or use the native ID requested by the source. `/` is the root of the selected space. |

When a folder prompt accepts both a path and an ID, start a path with `/`.
Enter `-` at that prompt to restore its default during editing.

### Network reachability

Check both the provider API and an original file from the machine running
mweave. A successful directory listing only proves API reachability.
For HTTP-backed sources, configure `HTTP_PROXY` for HTTP or `HTTPS_PROXY` for
HTTPS as needed. Check that `NO_PROXY` leaves the required traffic on that
route. PikPak may use separate hosts to list files and deliver downloads.
[PikPak network guidance](https://mypikpak.com/en-US/faq)

## Provider-specific access

A source location can be a provider path or ID, a collection URL, an object
container or a root mode. Git's `options.ref` selects a branch, tag or
revision. A `credential.ref` names a credential location. Online document
`export_formats` select the file bytes read by `get` and `cp`.
To share the mount with a client, [set up an export](exports.md).

### Servers and hosted storage

The default ports are 22 for SFTP, 21 for FTP and explicit FTPS, 990 for
implicit FTPS, and 445 for SMB. For Azure Blob, issue a container SAS with
list permission in Azure and give mweave the SAS token, with or without
its leading `?`.

SFTP and SMB support exclusive file creation and directory creation.
The Baidu Netdisk Open route supports creating files and directories at unused paths. FTP/FTPS and UPYUN support directory creation. Bunny supports browsing
and reading. Upload and deletion commands depend on the chosen source and route.

Azure Blob uses `key:/MOUNT:KEY`. Browse it with `ls key:/MOUNT:`. Its
default is read-only. Set both `part_size` and `max_buffered_bytes` to
enable native exclusive creation and complete replacement. The SAS
also needs the relevant mutation permission.

For Bunny, use the regional URL and zone password from the storage zone's
settings. For UPYUN, use the bucket address and a storage operator assigned
to the bucket. Its operator account supplies the password credential.

### Drive and team integrations

Choose Baidu Netdisk, then Website sign-in when adding
a mount. Sign in once in the dedicated browser profile and choose a folder.
Use `mweave get /baidu/path/to/file.zip file.zip` when the website offers
ordinary browser download for that file. If the mount covers the personal drive
root, use `mweave ls trash:/baidu` to see recycled entries, original paths,
and deletion times when supplied.

For the Open API connection, obtain an access token authorized for the Baidu developer
application and account. Choose an absolute directory covered by that grant.
The granted directory can be narrower than the account root.

Choose MediaFire and Website sign-in. Complete sign-in
on MediaFire and close the dedicated browser window after My Files appears.
Use `mweave get` for ordinary whole-file downloads that MediaFire makes available. Use `put FILE ADDRESS` to create a nonempty file and
`mkdir ADDRESS` to create a directory. Both refuse an occupied name.
Uploads use a private local staging area with an 8 GiB limit per mount.
Reconnect the mount if MediaFire asks you to sign in again.
For a website mount rooted at My Files, use `mweave ls trash:/mediafire`
to browse recycled files and folders. The native listing omits the original path.

Choose PikPak and supply a Personal Access Token with
**Read files** permission from **Account & Security > Connected Apps**.
Leave the folder ID empty for the token's account root, or enter the ID of
a folder that the token can read. PikPak supports ordinary downloads and
single byte ranges.
[PikPak access and permissions](https://mypikpak.com/en-US/faq) ·
[Folder IDs](https://github.com/pikcloud/skills/blob/main/skills/pikpak-cli/SKILL.md#file-browsing)

Choose Yandex Disk and reference a Yandex OAuth access token. Keep `/` to mount
the personal drive or enter a folder path such as `/Archive`. For a personal
drive mounted at `/yandex`, use `mweave ls trash:/yandex` to browse the recycle bin.
[Yandex Disk REST authorization](https://yandex.ru/dev/yandex-360/disk/rest/ru/concepts/quickstart)

Website sign-in is available for Guangya Pan and Tianyi Cloud
Drive personal accounts. Sign in, open your files, close the browser window,
and choose the folder to mount. The website determines which files are
eligible for ordinary whole-file downloads. Guangya Pan also offers the Open
API connection for approved applications. For a Tianyi personal drive mounted
at `/tianyi`, use `mweave ls trash:/tianyi` to browse the recycle bin.

Use `options.export_formats` to map a Google Workspace
MIME type to an output MIME type, for example
`{"application/vnd.google-apps.document":"application/pdf"}`. To browse a shared
drive's recycle bin, set the mount's `root_id` to the shared drive ID and use
`mweave ls trash:/drive` for a mount at `/drive`.

Dropbox downloads ordinary files with the same account token. Set
`export_format` for files that require export.
Use an empty string for the provider's default format. Omit the field to
request ordinary downloads only.
[Google Drive export](https://developers.google.com/workspace/drive/api/reference/rest/v3/files/export) ·
[Dropbox namespace setup](https://developers.dropbox.com/en-us/dbx-team-files-guide)

Use the HTTPS installation address for a remote Cloudreve or Seafile
server. Ask its operator for a token with access to the location. For
Seafile, get the unencrypted library's `id` from the authorized library
list. The saved token reference is scoped to the server's installation URL,
including its path.
[Cloudreve authentication](https://docs.cloudreve.org/en/api/auth) ·
[Seafile library list](https://seafile-api.readme.io/reference/get_api2-repos)

Get the Feishu folder token from an authorized Drive listing or the
organization's app administrator. It identifies the folder. An app or user
access token with permission is required to read it.
Feishu lists folders and uploaded files by default. Set
`options.export_formats` in
the mount record to enable selected online document types, for example
`{"docx":"pdf"}`. A `get` or `cp` of an enabled document starts an export and
streams the completed result. Use a destination name with the chosen
extension, such as `mweave get /team/Notes ./Notes.pdf`. Listing and metadata
queries leave export tasks alone. A cancelled command ends local polling.
Feishu can finish a task already accepted by the service.

A Guangya Pan token reference binds to its application ID. Supply a
compatible reference when switching applications.
[Guangya Pan business API](https://github.com/guangyapan/agent-skills/blob/master/skills/guangyapan-open-api/references/business-api.md) ·
[Fangcloud setup](https://open.fangcloud.com/wiki/v3/) ·
[KDocs list](https://developer.kdocs.cn/server/personal/files.html) ·
[KDocs download](https://developer.kdocs.cn/server/personal/download.html)

Find a Box folder ID in the folder URL (`/folder/123`), or use `0` for the
account root. Box streams ordinary files. Web links appear in listings and
`get` returns `unsupported_operation` for them. If the token has access to the
recycle bin, use `mweave ls trash:/box` on an account-root mount at `/box`.
[Box folder IDs](https://developer.box.com/reference/get-folders-id) ·
[Box downloads](https://developer.box.com/reference/get-files-id-content) ·
[Box recycle bin](https://developer.box.com/reference/get-folders-trash-items)

Tencent Docs browsing requires `scope.drive.readonly`. A credential
reference binds to the configured `client_id` and `open_id`. To stream the
provider's default export for a supported document, set `allow_export` to
`true` and grant `scope.drive.exportable`. Listing and stat do not submit
exports. Each export request counts toward the provider's daily limit of
nine per user, including a submitted export whose local copy later fails.
Cancellation ends local polling. A task already accepted by Tencent Docs
may continue at the provider.
[Tencent Docs authorization](https://docs.qq.com/open/document/app/oauth2/) ·
[Folder listing](https://docs.qq.com/open/document/app/openapi/v2/file/folders/list.html) ·
[Export and quota](https://docs.qq.com/open/document/app/openapi/v2/file/export/async_export.html)

360 AI Cloud Disk supplies a personal API key for read-only access to the
personal root. The default record uses `options: {}`. 360 describes the key
as a limited noncommercial trial.
[360 API key](https://open.yunpan.360.cn/docs/mcp-server/preparation/) ·
[360 download link tool](https://open.yunpan.360.cn/docs/skills/tools/#get-download-url)

Gokuai, DingTalk, WeCom and SMH support browsing and ordinary file reads.
For Gokuai, choose the library ID and secret from its developer grant.
For DingTalk, get the space ID, folder dentry ID and operator union ID
from the internal app integration or administrator. The app needs
`Storage.File.Read` and `Storage.DownloadInfo.Read`. For WeCom, get the
space and folder IDs from the authorized Wedrive integration or administrator.
A listed online document can have an unavailable body. In Tencent SMH,
the library setup supplies its ID. For a multi-tenant library, get the
space ID from the integration that provisioned the tenant. Use the
business token issued for that library and space. The default API origin
is `https://smh.tencentcs.com`.
[Gokuai library setup](https://developer.gokuai.com/grant/library.html) ·
[DingTalk authorization](https://www.alibabacloud.com/help/zh/polardb/polardb-for-postgresql/sync-dingtalk-documents-to-the-knowledge-base) ·
[Wedrive downloads](https://developer.work.weixin.qq.com/document/path/97881) ·
[SMH library setup](https://cloud.tencent.com/document/product/1339/69098) ·
[SMH business token](https://cloud.tencent.com/document/product/1339/71159)

A Gokuai secret reference binds to the selected library. An SMH token
reference binds to its API origin, library and space. Directory changes
within that scope can keep the reference. Supply a compatible reference
when changing the bound scope.

### Repositories and IPFS

Repository trees, release assets and IPFS are read-only sources. GitHub Repo
and AtomGit select a commit when you open the mount. A later command or
a server restart can pick up a new commit from a moving branch. Specify a full commit SHA for
repeatable selection across invocations. Repository reads return stored Git
bytes, including Git LFS pointers. CodeArts Repo requires a commit SHA.

GitHub Releases and CNB mount the uploaded assets for a published release tag.
[GitHub release assets](https://docs.github.com/en/rest/releases/assets#get-a-release-asset) ·
[CNB Open API](https://docs.cnb.cool/zh/develops/openapi.html)

IPFS trusts the selected Kubo RPC service to read the configured CID. Use a
trusted local or private endpoint. Kubo RPC is a privileged service. Optional
Bearer authentication is available over HTTPS and binds to the configured
origin and proxy path prefix.
[Kubo RPC and authentication](https://docs.ipfs.tech/reference/kubo/rpc/#authentication)

## WebDAV presets

Use the WebDAV collection address, username and password supplied by
the provider. [Reference the password](configuration.md#configuration-and-secrets)
and check that the app or account has the desired folder permissions.

| Service | Where to get the values |
| --- | --- |
| Nutstore (`nutstore`) | The wizard offers the Nutstore address. Use your account email and generate a third-party app password in [Nutstore settings](https://help.jianguoyun.com/?p=5677). |
| 123 Cloud Drive (`pan123` → `webdav`) | The wizard prints the setup link. Check whether your account offers Tools → Third-party mounting, then enter the issued WebDAV collection URL and app password reference. [123 WebDAV guide](https://www.weibo.com/ttarticle/p/show?id=2309405214103219339373) |
| FEB (`febbox`) | In Console → Settings → WebDAV, check whether your plan can create a WebDAV account. Use the issued collection, username and password. The account tested for migration required VIP. [FEB WebDAV](https://www.febbox.com/faq) |
| BlueDisk (`bluedisk`) | Create a WebDAV account under WebDAV configuration and use the issued collection URL, username and password. Registration currently includes 100 GB and free WebDAV. [BlueDisk](https://www.lansod.cn/) |
| Qicai Cloud (`qicaiyun`) | Use the collection URL and credentials for your 七彩云网盘 account. Registration includes 10 GB and WebDAV. The free plan leaves transfer and concurrency limits unspecified. [Qicai plans](https://www.06dn.com/docs/plan-comparison/) · [WebDAV setup](https://www.06dn.com/docs/webdav/) |

Before adding a WebDAV source to a Pool, use a dedicated private collection
to verify exclusive creation, complete and range reads, and actual quota recovery.
Private WebDAV shard cleanup requires a strong ETag and conditional DELETE.

## Browser-based file access

Mount setup and reauthorization open a dedicated sign-in window. File
commands and protocol exports reuse that session in the background. If it
expires, use `mount edit PATH` to sign in to the same account and folder.

All website mounts support listing and reading files eligible for an ordinary
download. The table lists additional CLI operations. Use a destination ending
in `/` to move a file into an existing directory when the source offers that
operation. The CLI reports the path selected by the service.

| Website source | `put` / `mkdir` | `mv` | `trash` |
| --- | --- | --- | --- |
| Aliyun Drive, with write access | Both | Rename or move a file to an exact unused path | Single file |
| 123 Cloud Drive | — | Rename a file, or move it into an existing directory | Single file |
| China Mobile Cloud | Both | Rename a file, or move it into an existing directory | Single file |
| MediaFire | Both | Move a file into an existing directory | File or whole directory |
| Guangya Pan | `mkdir` | Rename a file, or move it into an existing directory | — |
| Tianyi Cloud Drive | — | Rename a file within its directory | Single file |
| 115, Quark, UC | — | — | Single file |
| LanZou Cloud | — | — | Single file |
| Baidu Netdisk | — | — | — |

`rm` requires direct file removal. These website routes provide no `rm`
capability. On a writable WebDAV export of a MediaFire website mount, deleting
a collection moves it and its descendants to MediaFire Trash.

Use the provider's website to recycle files on Baidu Netdisk and Guangya Pan.

### Browse a LanZou Cloud account

`lanzou` browses private folders. Downloads use the file's existing share
through the password-protected LanZou download page. Use `trash ADDRESS`
to move one file to LanZou's recycle bin. Restore the file from the recycle
bin on the LanZou website.

### Connect to a China Mobile Cloud personal drive

`mobilepan` browses the personal drive and downloads originals. Use `mkdir` to create a
directory and `put FILE ADDRESS` to
upload a nonempty file. Use `mv` to rename a regular file within its current
directory. These operations reject names already used by a file or directory.
Use `trash` to recycle a regular file. Use `mweave ls trash:/mobile` to browse
recycled entries when a mount named `/mobile` covers the personal drive root.
The list shows deletion time when supplied. Restore files on the website.

### Browse a UC Cloud Drive account

`uc` reads nonempty files sequentially or with a single byte range.
It uses the site's Download action for the selected file.

### Browse a 123 Cloud Drive account

Run `mweave mount add /123Pan`, choose
`pan123` and accept `website`. Sign in to 123 Cloud Drive once and select the
folder to mount. Use `mweave ls /123Pan` to browse and `mweave get` to download
files the website makes available for ordinary download. Use `mv` to rename
a regular file in its current directory and `trash` to recycle it.

### Browse a Quark Cloud Drive account

`quark` reads original files, including a single byte range, through the
saved website session. It can also move a single regular file to the recycle
bin. Use the Quark client to browse the bin when the website prompts for it.
Choose a read-only WebDAV export for this route. The official upload tool
uses separate authorization, and this website connection has no verified
exclusive publication when a destination already exists.
[Quark upload tool](https://github.com/quark-clouddrive/quarkclouddrive_offical/blob/main/skills/quarkclouddrive/references/file-upload.md)

## S3-compatible storage

S3 setup offers `aws`, `bos`, `cos`, `kodo`, `ks3`, `oss`, `r2`,
`us3` and `zos`. Regional presets provide an example endpoint. Enter
the HTTP or HTTPS service origin for your bucket's region if it differs.
R2 asks for the account's S3 service origin. The signing region selects the
request-signing scope. The bucket and optional key prefix select the objects
to mount. For example, a named reference
has `"credential":{"kind":"profile","ref":"my-storage"}`. Use `path_style`
for a service configured for path-style addressing. Add a mount or replace
its credential to verify the selected prefix with a listing request.
A bucket can also be listed later with `ls key:/objects:`.
[AWS SDK settings and credentials](https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/configure-gosdk.html) ·
[ZOS endpoints](https://www.ctyun.cn/document/10026735/11093379)

## Connect Dropbox

In the [Dropbox App Console](https://www.dropbox.com/developers/apps),
create or use a user-scoped app and enter its public app key in the wizard
or set `MWEAVE_DROPBOX_APP_KEY`. A development app can connect to your own
Dropbox account. The CLI uses a public client with PKCE. Register the exact
redirect
`http://localhost:53682/callback` and enable `account_info.read`,
`files.metadata.read` and `files.content.read`. The local port must be
available during consent. For a new writable mount, enable
`files.content.write` on the app and select `read_write` in the wizard before
authorizing. In JSON this is `options.allow_create: true`. A saved read-only
grant needs new consent after changing its mount to read/write.
`put` creates files and `mv` moves files or directories
inside the same Dropbox mount. A complete target path requires an unused
name. A destination ending in `/` lets Dropbox select a name on collision.
Case-only renames are unavailable. On the same write-enabled mount, `trash`
recycles one regular file using its native ID and revision. Restore it from
Dropbox's Deleted files page.
[Dropbox OAuth flow](https://docs.dropboxapi.com/riviera/docs/get-started/authorization) ·
[Development apps and production approval](https://docs.dropboxapi.com/dropbox-api/docs/developer-resources/developer-guide)

The app's authorized root is the default. For a team namespace, get its
`namespace_id` from the authorized Dropbox API or the team administrator.
Reauthorization keeps the account and app and requests any additional
scope needed by mounts sharing the grant in the selected configuration.
[Dropbox team namespaces](https://developers.dropbox.com/en-us/dbx-team-files-guide)

## Connect Google Drive

For your own account, create a Google Auth Platform project in **Personal**
mode. Choose **Desktop app**, download the OAuth client JSON and enable the
Drive API in that project. Give the wizard the JSON file path and consent to
`drive.readonly` with the Google account that created the project.
The wizard uses a local port assigned by the operating system.
[Personal mode setup](https://support.google.com/cloud/answer/15544987) ·
[Drive scopes](https://developers.google.com/workspace/drive/api/guides/api-specific-auth)

Personal mode requires no OAuth app review and has no seven-day test token
expiry. You can reuse an existing Desktop app client. Existing External or
Internal projects cannot switch to Personal. An External project in Testing
issues seven-day refresh tokens for this scope. Work or school accounts are
subject to administrator policy. For a shared drive, use its ID or a folder ID
from the authorized Drive API or the workspace administrator.
[Google audience and publishing status](https://support.google.com/cloud/answer/15549945)

## Connect Aliyun Drive Open

Choose `alipan` → `open`. Obtain a renewable-grant-capable App ID from an
approved Aliyun Drive application. Enter it in the wizard or set
`MWEAVE_ALIPAN_APP_ID`, then scan the QR code in the Aliyun Drive app.
The wizard obtains the drive ID after you select a drive. For an existing
Rustic repository on the resource drive, choose `resource` and the original
folder.

Choose read access for browse and recovery. Read/write enables ordinary
exclusive creation. A WebDAV recovery export can be read-only. WebDAV
backup writes require complete publication, which the Open route does not
provide.
[Aliyun Drive developer portal](https://www.alipan.com/developer/) ·
[Official QR authorization](https://github.com/alibaba/aliyunpan-ios-sdk/blob/main/Sources/AliyunpanSDK/AliyunpanCredentials/AliyunpanQRCodeCredentials.swift)

With a grant that includes file write access, use `trash` to recycle one
regular file.
[Aliyun Drive OpenSDK recycle endpoint](https://alibaba.github.io/aliyunpan-ios-sdk/Classes/AliyunpanFileScope/TrashFileToRecyclebin.html)

## Connect Aliyun Drive through the website

Choose `alipan` → `website` for ordinary account sign-in and selection of
a resource-drive folder. Keep the site's remember sign-in option enabled
if offered. A plain-text page is the sign-in completion signal. Choose
read-only access or enable writes during setup or in `mount edit`.
Saving writable access prepares a staging folder on that resource drive.
mweave reuses its verified folder for the same account and drive and
hides it from mounted views.

Use `put` to upload a new file of known size, `mv` to rename or move a file
inside the mount, and `trash` to recycle a file. Move and upload refuse an
occupied name. For backups, see [WebDAV with Rustic](exports.md#use-webdav-with-rustic).
Stop a running `serve` if it holds the saved website session you need to edit.

Writable mounts keep a local record of in-flight staging files. When a
writable mount opens, it checks older records and may recycle verified
abandoned files. Active writes and moves whose outcome remains uncertain
are retained. `staging_recovery_pending` reports unresolved records.
Recycling removes files from the staging folder. Space reclamation follows
the cloud service's recycle-bin policy.

## Connect Tencent Weiyun

Weiyun asks you to approve account-wide access on its website. Select the
mounted folder in mweave after consent. The mount is read-only and scoped
to that folder. To replace this grant choose **Switch authorization** in
`mount edit`.
The `reference` route uses a personal MCP token issued by Weiyun.
[Weiyun authorization and personal token](https://www.weiyun.com/act/openclaw)

## Connect 115 Open

Get an approved App ID from 115 Open. Registering your own app requires
developer and application review. Enter the approved App ID when authorizing by
QR code, or set `MWEAVE_115_APP_ID`. Scan the code with the 115 app.
[115 Open developer registration](https://open.115.com/) ·
[115 Open scan authorization](https://open.115.com/doc/115开放平台/接入指南/接入授权/手机扫码授权PKCE模式/获取设备码和二维码内容.md?raw=true)

Stop a running `serve` or shell before renewing the authorization. If the
token is rejected, open `mount edit` and follow the recovery prompt.

Use the `website` connection for single-file `trash`. A personal account root
mounted at `/115` lists recycled files and folders with `mweave ls trash:/115`.
This works on both the Website and Open connections.
Entries originally in the drive root can display their original location.
The 115 Open delete API reports submission for processing.
[115 Open recycle list](https://open.115.com/doc/115开放平台/API列表/文件管理/回收站列表.md?raw=true)

## Connect 123 Open

Choose `pan123` → `open` if you have a Client ID and Client Secret issued
by 123 Open for the account you intend to mount. Choose **Use application credentials**
and supply the ID and a Client Secret reference. Keep the reference available
so mweave can renew access. For an existing provider token, choose the access
token reference option.

Select `read_write` with a grant that has file write access. It enables
`mkdir` and `put` for new names. For JSON settings, use
`"allow_write": true`. The upload buffer defaults to 64 MiB. Set
`max_upload_bytes` to increase it up to 1,000,000,000 bytes. Named local
inputs have a known length. For stdin, provide `--size`. With a grant that
permits recycling files, set `options.allow_remove` to `true` to enable
`trash` for a single file on the Open connection. Directory removal,
permanent removal and browsing the recycle bin require separate capabilities.

To renew the same account's authorization, open `mount edit`. Choose
**Switch authorization** to connect only the selected mount to another account.
[123 Open application setup](https://123yunpan.yuque.com/org-wiki-123yunpan-muaork/cr6ced/hpengmyg32blkbg8) ·
[Token issuance](https://123yunpan.yuque.com/org-wiki-123yunpan-muaork/cr6ced/gn1nai4x0v0ry9ki)

## Connect Microsoft Graph

Get the Application (client) ID and Directory (tenant) ID from Microsoft
Entra. Use `consumers` for personal Microsoft accounts. Enable public
client flows for the applicable account type. The CLI requests delegated
`Files.Read`, `User.Read` and `offline_access`. On the `device` route,
open the Microsoft verification URL and enter the displayed code.
[App registration](https://learn.microsoft.com/en-us/entra/identity-platform/scenario-desktop-app-registration) ·
[Device authorization](https://learn.microsoft.com/en-us/entra/identity-platform/v2-oauth2-device-code)

Supply the drive ID separately. Get the `id` from an authorized Graph
request such as `GET /me/drives` or `GET /sites/{siteId}/drives`, or ask
the organization's Graph administrator. Then select a folder in that
drive. The managed device route uses global Microsoft Graph. Use an
external token issued for the configured endpoint for other deployments.
Use `mkdir` or single-file `trash` on an ordinary drive with a write-authorized
token. For example, reference a delegated token with `Files.ReadWrite`.
The managed device route requests read access.
[List drives](https://learn.microsoft.com/en-us/graph/api/drive-list?view=graph-rest-1.0) ·
[Graph deployments](https://learn.microsoft.com/en-us/graph/deployments)

## Pool mounts

This source requires a Pool-enabled binary. Check `mweave mount add --help`
for `pool`. Add a Pool mount with `mount add --from FILE` using a record of
this form.

~~~json
{
  "at": "/pool",
  "driver": "pool",
  "options": {
    "metadata_path": "pool.db",
    "catalog_id": "books",
    "catalog_members": ["a", "b"],
    "data_shards": 2,
    "parity_shards": 1,
    "shard_bytes": 1048576,
    "max_buffered_bytes": 3145728,
    "members": [
      {"id":"a","identity":"private-a","failure_domain":"disk-a","driver":"local","options":{"root":"private/a"}},
      {"id":"b","identity":"private-b","failure_domain":"disk-b","driver":"local","options":{"root":"private/b"}},
      {"id":"c","identity":"private-c","failure_domain":"disk-c","driver":"local","options":{"root":"private/c"}}
    ]
  }
}
~~~

Create private directories for the members and the local index. Relative
paths start at the configuration directory. Give each member a stable ID,
a private root, and its own credential reference where needed. A member may
store Pool files by tree path or by exact object key. Give roots on the same
disk or in the same account the same failure domain. Choose two writable
members in independent failure domains for `catalog_members`. Keep the
`catalog_id` and those roots with the saved Pool configuration. The example
uses two data shards and one parity shard. Additional data shards need
additional writable failure domains. `max_bytes` optionally caps a member.

Pool normally requires native permanent deletion to reclaim a member's space.
Set `reclaim_on_delete` to `true` for a dedicated private member root only
after testing that the member's conditional deletion removes the uploaded
bytes and restores the provider's available space. A WebDAV strong ETag and
conditional DELETE protect the file identity. Verify quota recovery on the
provider account separately.

Use `ls pool/books`, `put notes.txt pool/books/notes.txt`, and
`get pool/books/notes.txt notes.txt`. Listings group keys at slash boundaries.
File operations use exact keys. The explicit form `key:/pool:books/notes.txt`
addresses an exact key and `ls 'key:/pool:books/'` lists raw keys in that
prefix. Export the Pool through [S3](exports.md#s3) or
[WebDAV](exports.md#webdav).

Back up the local index with the Pool stopped. mweave can rebuild a missing
index as read-only from the member catalog.
If a member goes offline or its credential is unavailable, known objects
remain readable while enough verified shards are reachable. Writes require
both catalog members and enough writable failure domains. A diagnostic names
members that could not be opened. Only one process may hold the local index.
While `serve` is running, use one of its exports. Stop it before opening the Pool in a
separate CLI process. A competing process returns `pool_in_use`.

For a Pool created with the older tree format, use the previous binary to
read its files, then copy them as keys into a new Pool with separate roots
and a separate index. Keep the old Pool available until the copy is verified.

## Source options

Use this reference with [`mount add --from`](configuration.md#use-a-prepared-record).
The installed binary lists available IDs in `mweave mount add --help`.

| `driver` | Record settings and route |
| --- | --- |
| `alipan` | Use the wizard-generated record from [website sign-in](#connect-aliyun-drive-through-the-website) or [official scan authorization](#connect-aliyun-drive-open). |
| `local` | `root` is a host directory. |
| `webdav` | `root_url` selects the collection. Set `username` and a credential reference for Basic authentication, or omit both for anonymous access. |
| `nutstore`, `febbox`, `bluedisk`, `qicaiyun` | Use the same options as `webdav` with the connection details from [WebDAV presets](#webdav-presets). |
| `pan115` | Use [phone scan authorization](#connect-115-open) or reference an existing access token. Select a folder with `root_path` or `root_id`, or omit both for the account root. |
| `pan123` | Use [application credentials](#connect-123-open) or reference an existing access token. Select a folder with `root_path` or `root_id`, or omit both for the account root. |
| `baidupan` | Set `root_path` to an explicit absolute directory covered by your Baidu Netdisk authorization. Reference an existing access token. |
| `graphdrive` | Set a known `drive_id` and a drive-relative `root_path` or `root_id`. Use `/` for the drive root. Choose [device authorization](#connect-microsoft-graph) for global Microsoft Graph, or reference an existing access token for the selected endpoint. |
| `googledrive` | Use [browser authorization](#connect-google-drive) or reference an existing Drive access token. Set `root_id` or `root_path`, or omit both for the authorized root. Use a folder ID for a shared drive or one of its folders. |
| `dropbox` | Use [browser authorization](#connect-dropbox) or reference an existing Dropbox access token. Set `root` to `default` for the app's authorized root, `account` for the account root, or `namespace` with `namespace_id`. An optional `root_path` selects a folder within that root. |
| `cloudreve` | Set the V4 server `endpoint` and `root_uri` for a folder in the account tree, such as `cloudreve://my/Documents`. The guide defaults to `cloudreve://my/`. Reference an existing access token. |
| `seafile` | Set `server_url`, including the installation path if present, and the `library_id` of an unencrypted library. `root_path` defaults to the library root. Reference a Seafile API token. |
| `feishudrive` | Set `root_id` to the native folder identifier, called a folder token by Feishu. Supply a separate app or user access token with permission to read it. With file deletion permission, set `allow_remove` to `true` for single-file `trash` of uploaded files. |
| `fangcloud` | Set `root_path` or a positive numeric `root_id` as a string. Omit both for the personal root. Reference an enterprise integration's user access token. |
| `guangyapan` | Set the approved application `client_id` and optionally `root_id`. Reference a user token for that application. Omit `root_id` for the account root. |
| `kdocs` | Set `root_path` to a folder under My Documents or omit it for the root. Reference a user token with personal-file listing and download access. |
| `box` | Reference a Box access token with read access. Set `root_id` to a folder ID or omit it for the account root (`0`). |
| `tencentdocs` | Set the folder `root_id`, application `client_id`, and user `open_id`. Reference the matching user access token. Run the integration from the approved application's backend. |
| `lanzou`, `mobilepan`, `uc`, `quark` | Use the wizard-generated record from [website sign-in](#browser-based-file-access). |
| `weiyun` | Use [browser authorization](#connect-tencent-weiyun) or reference a personal MCP token. Browser authorization covers the entire account. Mount its root or use `root_path` to mount a read-only subfolder. |
| `yandex` | Reference a Yandex OAuth access token. `root_path` defaults to `/` on the personal drive. Use `app:/` or `app:/Folder` with an app-folder token. |
| `yunpan360` | Reference a personal 360 AI Cloud Disk API key. The key selects the account's personal root. |
| `gokuai` | Set `library_id` and optionally `root_path`. Reference the secret issued for that library's developer authorization. |
| `dingtalkdrive` | Set `space_id`, `root_id` (folder dentry ID), and `operator_union_id`. Reference an approved internal app access token. The operator needs access to the folder. |
| `wecomdrive` | Set `space_id` and `root_id` (folder ID). Reference an app access token authorized for Wedrive. |
| `tencentsmh` | Set `library_id` and, for a multi-tenant library, `space_id`. An optional `root_path` selects a directory. Reference a business access token for the library and space. Set `endpoint` in the mount record for a dedicated HTTPS API origin. |
| `sftp` | Set `address` and `username`. `root_path` defaults to the remote home. `known_hosts` defaults to the current user's SSH known hosts file. Use a password reference, or set `identity_file` and reference its passphrase if encrypted. |
| `ftp` | Set `address`, `username` and a password reference. `root_path` defaults to `/`. `security` defaults to `explicit_tls`. Use `implicit_tls` for implicit FTPS or `plain` for a server that requires unencrypted FTP. A `ca_file` supplies trusted PEM certificates for FTPS in place of system trust. |
| `smb` | Set `server`, `share`, `username` and an NTLM password reference. Set `domain` if required. `root_path` defaults to the share root. The client requires SMB message signing. |
| `azureblob` | Set `container_url` without a query and reference a container SAS token. An optional slash-terminated `prefix` limits the exact-key view. |
| `bunny` | Set `root_url` to the regional storage URL including the zone and optional folder. Reference the zone password. |
| `upyun` | Set `root_url` including the bucket and optional folder, and `operator`. Reference the operator password. |
| `githubrepo`, `atomgit` | Set `repository` to `owner/name` and `ref` to a commit or a supported branch or tag reference. An optional `root_path` selects a subtree. Use a token reference for private access. |
| `githubreleases` | Set `repository` to `owner/name` and `tag` to a published release tag. Use a token reference for private access. |
| `cnbreleases` | Set `repository` to the CNB path, such as `org/team/project`, and `tag` to a published release tag. Reference a token with `repo-release:r`. |
| `codeartsrepo` | Set the regional HTTPS `endpoint`, numeric `repository_id` and full `commit_sha`. An optional `root_path` selects a subtree. Reference a Huawei Cloud IAM user token. |
| `ipfs` | Set `root_cid` to a UnixFS directory CID. `endpoint` defaults to the local Kubo RPC at `http://127.0.0.1:5001`. HTTPS endpoints can use a Kubo bearer token reference. |
| `s3` | Set `bucket`. An optional slash-terminated `prefix` limits the view. The AWS SDK supplies credentials and can supply the AWS region. A custom `endpoint` takes an explicit `region` and a named SDK `profile` with its own credential source. |
