package cliapp

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"iter"
	"net"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave/protocols/webdav"
)

type exportProtocol struct {
	name, port, secret string // SSH uses key files instead of a secret reference.
	username, keys     bool
}

var exportProtocols = [...]exportProtocol{
	{name: "webdav", port: "8787", secret: "Client password", username: true},
	{name: "http", port: "8787", secret: "Client bearer token"},
	{name: "sftp", port: "2222", username: true},
	{name: "ftp", port: "2121", secret: "Client password", username: true},
	{name: "s3", port: "9000", secret: "S3 secret access key", keys: true},
}

var exportProtocolNames = func() []string {
	names := make([]string, len(exportProtocols))
	for i, protocol := range exportProtocols {
		names[i] = protocol.name
	}
	return names
}()

func protocolFor(name string) exportProtocol {
	if i := slices.Index(exportProtocolNames, name); i >= 0 {
		return exportProtocols[i]
	}
	return exportProtocol{}
}

type Export struct {
	Protocol     string           `json:"protocol"`
	Listen       string           `json:"listen"`
	Root         string           `json:"root"`
	Access       string           `json:"access,omitempty"`
	Auth         ExportAuth       `json:"auth"`
	TLS          *exportTLS       `json:"tls,omitempty"`
	HostKeyFile  string           `json:"host_key_file,omitempty"`
	PassivePorts *portRange       `json:"passive_ports,omitempty"`
	S3           *S3ExportOptions `json:"s3,omitempty"`
	CreateOnly   *bool            `json:"create_only,omitempty"`
}

type ExportAuth struct {
	Username      string         `json:"username,omitempty"`
	Credential    *CredentialRef `json:"credential,omitempty"`
	PublicKeyFile string         `json:"public_key_file,omitempty"`
	AccessKeyID   string         `json:"access_key_id,omitempty"`
}

type exportTLS struct {
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
}

func (e exportTLS) paths(base string) (cert, key string) {
	return HostPath(base, e.CertFile), HostPath(base, e.KeyFile)
}

func (e Export) multipartDirectory(base string) string {
	if e.S3 == nil || e.S3.Multipart == nil {
		return ""
	}
	return e.S3.Multipart.directory(base)
}

func (e Export) validate() error {
	host, port, err := net.SplitHostPort(e.Listen)
	number, portErr := strconv.ParseUint(port, 10, 16)
	user, ref := e.Auth.Username, e.Auth.Credential
	protocol := protocolFor(e.Protocol)
	if protocol.name == "" {
		return InvalidConfig("Choose a supported export protocol.")
	}
	if err != nil || portErr != nil || number == 0 {
		return InvalidConfig("Enter a local listen address with a port from 1 to 65535.")
	}
	if e.Access != "" && e.Access != "read" && e.Access != "read_write" {
		return InvalidConfig("Export access must be read or read_write.")
	}
	if e.CreateOnly != nil && (protocol.name != "webdav" || e.Access != "read_write") {
		return InvalidConfig("The WebDAV publication option requires a read-write WebDAV export.")
	}
	if e.PassivePorts != nil && (protocol.name != "ftp" || e.PassivePorts.First == 0 || e.PassivePorts.Last < e.PassivePorts.First) {
		return InvalidConfig("FTP passive ports need an ordered range of ports from 1 to 65535.")
	}
	if protocol.keys {
		if e.S3 == nil || !bucketName.MatchString(e.S3.Bucket) || e.S3.MaxPutBytes < 0 ||
			e.S3.Region != "" && !sigV4Name(e.S3.Region) || !sigV4Name(e.Auth.AccessKeyID) {
			return InvalidConfig("S3 needs a bucket, a valid signing region and access key ID, and a nonnegative PUT limit.")
		}
		if e.S3.UnversionedDelete && e.Access != "read_write" {
			return InvalidConfig("S3 object deletion requires read_write access.")
		}
		if m := e.S3.Multipart; m != nil && (e.Access != "read_write" || strings.TrimSpace(m.StateDirectory) == "" ||
			m.MaxStagingBytes < 4096 || m.MaxObjectBytes < 0 || m.MaxObjectBytes > m.MaxStagingBytes ||
			m.RetentionSeconds < 0 || m.RetentionSeconds > int64((1<<63-1)/time.Second)) {
			return InvalidConfig("S3 multipart requires read_write access, a private state directory, a staging budget of at least 4096 bytes and valid optional limits.")
		}
	} else if e.S3 != nil || e.Auth.AccessKeyID != "" {
		return InvalidConfig("Bucket and access key ID settings are only used by S3 exports.")
	}
	invalidUsername := !utf8.ValidString(user) || strings.ContainsFunc(user, unicode.IsControl)
	if protocol.secret == "" {
		if e.TLS != nil || ref != nil || strings.TrimSpace(e.HostKeyFile) == "" || strings.TrimSpace(e.Auth.PublicKeyFile) == "" ||
			strings.TrimSpace(user) == "" || invalidUsername {
			return InvalidConfig("SFTP needs an SSH host private key file, client username and SSH client public key file.")
		}
		return nil
	}
	if e.HostKeyFile != "" || e.Auth.PublicKeyFile != "" {
		return InvalidConfig("SSH key files are only used by SFTP exports.")
	}
	if !secretReference(ref) {
		return InvalidConfig("Use env:NAME or file:PATH for the client credential.")
	}
	if !protocol.username && user != "" {
		return InvalidConfig("Client usernames are only used by WebDAV, FTP and SFTP exports.")
	}
	if protocol.username && (invalidUsername || user == "" ||
		protocol.name == "webdav" && strings.ContainsRune(user, ':') ||
		protocol.name == "ftp" && strings.TrimSpace(user) == "") {
		return InvalidConfig("Enter a valid client username for the selected protocol.")
	}
	if e.TLS != nil {
		if e.TLS.CertFile == "" || e.TLS.KeyFile == "" {
			return InvalidConfig("TLS needs a certificate file and its private key file.")
		}
	} else if ip := net.ParseIP(host); host == "" || (ip != nil && !ip.IsLoopback()) {
		return InvalidConfig("A cleartext export needs a loopback listen address.")
	}
	return nil
}

func exportCredentialConflict() error {
	return &Problem{Code: "credential_scope_conflict", Message: "A client credential reference is also used by a storage source.", NextAction: "Use separate references for protocol clients and storage sources."}
}

func (e Export) checkCredential(base string, sources iter.Seq[MountRecord]) error {
	if e.Auth.Credential == nil {
		return nil
	}
	files := credentialFileStats{}
	for m := range sources {
		if sameReference(e.Auth.Credential, m.Credential, base, files) {
			return exportCredentialConflict()
		}
	}
	return nil
}

func (app *App) exportScope(e Export, mount MountRecord) (exportScope, error) {
	scope := exportScope{root: core.Path(e.Root), writable: e.Access == "read_write"}
	if mount.At == "" {
		return scope, InvalidConfig("An export root must be within a saved mount.")
	}
	keys := protocolFor(e.Protocol).keys
	if !keys && e.Protocol != "webdav" {
		return scope, nil
	}
	if !keys {
		route, err := app.mountRoute(mount)
		if err != nil {
			return scope, err
		}
		keys = route.DefaultNamespace == core.KeyNamespace
	}
	if keys {
		prefix := strings.TrimPrefix(e.Root[len(mount.At):], "/")
		if prefix != "" {
			prefix += "/"
		}
		scope.root = core.Prefix(mount.At, prefix)
	}
	return scope, nil
}

type exportScope struct {
	root     core.Address
	writable bool
}

func (s exportScope) allows(action core.Action, addr core.Address) bool {
	if s.root == (core.Address{}) || addr.Namespace() != s.root.Namespace() {
		return false
	}
	if s.root.IsPrefix() {
		if addr.Space() != s.root.Space() || !strings.HasPrefix(addr.Value(), s.root.Value()) {
			return false
		}
	} else if !core.Within(addr.Value(), s.root.Value()) {
		return false
	}
	entry := !addr.IsPrefix() && addr.Value() != s.root.Value()
	switch action {
	case core.StatAction, core.ListAction:
		return true
	case core.ReadAction:
		return entry
	case core.CreateAction, core.WriteAction, core.RemoveAction, core.RemoveTreeAction:
		return s.writable && entry
	default:
		return false
	}
}

const DefaultS3Region = "us-east-1"

type S3ExportOptions struct {
	Bucket            string              `json:"bucket"`
	Region            string              `json:"region,omitempty"`
	MaxPutBytes       int64               `json:"max_put_bytes,omitempty"`
	UnversionedDelete bool                `json:"unversioned_delete,omitempty"`
	Multipart         *s3MultipartOptions `json:"multipart,omitempty"`
}

var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)

func sigV4Name(s string) bool {
	return s != "" && !strings.ContainsAny(s, "/,") && !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

type s3MultipartOptions struct {
	StateDirectory   string `json:"state_directory"`
	MaxStagingBytes  int64  `json:"max_staging_bytes"`
	MaxObjectBytes   int64  `json:"max_object_bytes,omitempty"`
	RetentionSeconds int64  `json:"retention_seconds,omitempty"`
}

func (m s3MultipartOptions) directory(base string) string { return HostPath(base, m.StateDirectory) }

type portRange struct {
	First uint16 `json:"first"`
	Last  uint16 `json:"last"`
}

type exportReceipt struct {
	Listen string `json:"listen"`
	Effect string `json:"effect"`
}

func addExport(app *App, ctx context.Context, saved ConfigSnapshot, a arguments, in io.Reader, out io.Writer) (any, string, error) {
	base := filepath.Dir(saved.Path)
	var e Export
	var err error
	var ask Prompt
	var selection credentialSelection
	defer func() { selection.file.clear() }()
	var publication core.PublicationCapabilities
	var namespace core.Namespace
	if a.from == "" {
		defer closeOnCancel(ctx, in)()
		var password secretPrompt
		ask, password = setupPrompts(ctx, in, out)
		e, err = promptExport(ask, out, func(root string) error {
			publication, namespace = configuredPublication(app, saved, root)
			_, err := webDAVWriteMode(publication, namespace, nil)
			return err
		}, func(protocol exportProtocol, proposed Export) (*CredentialRef, error) {
			if _, err := fmt.Fprintln(out, protocol.secret); err != nil {
				return nil, err
			}
			var err error
			selection, err = askStaticCredential(ask, password, saved, protocol.name+"-"+proposed.Listen, nil, func(ref *CredentialRef) error {
				proposed.Auth.Credential = ref
				return proposed.checkCredential(base, saved.credentialDeclarations().all)
			})
			return selection.ref, err
		})
	} else {
		var data []byte
		if data, err = readRecord(ctx, a.from, in); err == nil {
			err = DecodeObject(data, &e)
		}
	}
	if cancelErr := ctx.Err(); cancelErr != nil {
		return nil, "", cancelErr
	}
	if err != nil {
		return nil, "", err
	}
	receipt := exportReceipt{e.Listen, core.Unchanged.String()}
	saved.Value.Exports = append(saved.Value.Exports, e)
	if err := saved.Value.validate(); err != nil {
		return receipt, "", err
	}
	var writeMode string
	if e.Protocol == "webdav" && e.Access == "read_write" {
		if ask == nil {
			publication, namespace = configuredPublication(app, saved, e.Root)
		}
		createOnly, err := webDAVWriteMode(publication, namespace, e.CreateOnly)
		if err != nil {
			return receipt, "", err
		}
		switch {
		case !publication.Known:
			writeMode = "pending"
		case createOnly:
			writeMode = "create_only"
		default:
			writeMode = "create_and_replace"
		}
	}
	if ask == nil {
		if err := e.checkCredential(base, saved.credentialDeclarations().all); err != nil {
			return receipt, "", err
		}
	}
	if err := CheckStorageLocations(saved, false); err != nil {
		return receipt, "", err
	}
	if a.dryRun {
		pending := []string{"Source availability and export root", "Client credential or key files", "Listener binding"}
		if writeMode == "pending" {
			pending = append(pending, "WebDAV publication mode")
		}
		result := struct {
			exportReceipt
			DryRun        bool     `json:"dry_run"`
			Protocol      string   `json:"protocol"`
			Root          string   `json:"root"`
			Access        string   `json:"access"`
			Publication   string   `json:"publication,omitempty"`
			PendingChecks []string `json:"pending_checks"`
		}{
			receipt, true, e.Protocol, e.Root, cmp.Or(e.Access, "read"), writeMode, pending,
		}
		return result, "Dry run. Configuration unchanged.\n" + e.review(base, writeMode) +
			"Pending checks: " + strings.Join(result.PendingChecks, ", ") + ".\n", nil
	}
	if ask != nil {
		_, err = io.WriteString(out, e.review(base, writeMode))
		if err == nil && selection.deferred {
			_, err = fmt.Fprintln(out, "Provide the client credential before starting serve. A missing credential prevents all exports from starting.")
		}
		if err == nil {
			err = Confirm(ask, "Save export?")
		}
		if cancelErr := ctx.Err(); cancelErr != nil {
			return nil, "", cancelErr
		}
		if err != nil {
			return nil, "", err
		}
	}
	applied, err := saved.saveWithCredential(ctx, selection.file, false)
	if !applied {
		return receipt, "", err
	}
	receipt.Effect = core.Applied.String()
	return receipt, fmt.Sprintf("Saved %s export at %q.\n", e.Protocol, e.Listen), err
}

func configuredPublication(app *App, saved ConfigSnapshot, root string) (core.PublicationCapabilities, core.Namespace) {
	if record, ok := mountForPath(saved.Value.Mounts, root); ok {
		if source, err := PrepareMountSource(app, record, filepath.Dir(saved.Path)); err == nil {
			return source.Publication, source.Route.DefaultNamespace
		}
	}
	return core.PublicationCapabilities{}, core.TreeNamespace
}

func webDAVWriteMode(capabilities core.PublicationCapabilities, namespace core.Namespace, requested *bool) (bool, error) {
	if capabilities.Known && namespace == core.KeyNamespace && !capabilities.KeyConstraint {
		return false, &Problem{
			Code: "invalid_config", Message: "This mount supports a read-only WebDAV export.",
			NextAction: "Use read access or choose a mount with WebDAV write support.",
		}
	}
	mode, err := webdav.NegotiateWrite(capabilities, requested)
	if err != nil {
		return false, &Problem{
			Code: "invalid_config", Message: "The mount cannot provide the requested WebDAV publication mode.",
			NextAction: "Use read access, choose a mount with compatible publication, or omit create_only to select the mode automatically.",
		}
	}
	return mode, nil
}

func (e Export) review(base, writeMode string) string {
	summary := fmt.Sprintf("Export %q using %s at %q with %s access.\n", e.Root, e.Protocol, e.Listen, cmp.Or(e.Access, "read"))
	switch writeMode {
	case "create_only":
		summary += "File uploads create new files. Existing files are protected.\n"
	case "create_and_replace":
		summary += "File uploads can create and replace files.\n"
	case "pending":
		summary += "File upload capability will be checked at startup.\n"
	}
	if ref := e.Auth.Credential; ref != nil && ref.Kind == "file" {
		summary += fmt.Sprintf("Client credential file %q.\n", HostPath(base, ref.Ref))
	}
	return summary
}

func promptExport(ask Prompt, out io.Writer, checkWrite func(string) error, credential func(exportProtocol, Export) (*CredentialRef, error)) (e Export, err error) {
	if e.Protocol, err = AskMenu(ask, "Protocol", exportProtocolNames[0], exportProtocolNames...); err != nil {
		return e, err
	}
	protocol := protocolFor(e.Protocol)
	rootLabel := "Export root (mounted directory, for example /files)"
	if protocol.keys {
		rootLabel = "Export root (object mount or folder, for example /objects/books)"
	}
	if e.Root, err = ask(rootLabel, ""); err != nil {
		return e, err
	}
	e.Root = mountedPath(e.Root, true)
	if err = core.ValidatePath(e.Root); err != nil {
		return e, err
	}
	if e.Listen, err = ask("Local listen address", "127.0.0.1:"+protocol.port); err != nil {
		return e, err
	}
	choices := []string{"read", "read_write"}
	if protocol.name == "webdav" && checkWrite(e.Root) != nil {
		choices = choices[:1]
		if _, err := fmt.Fprintln(out, "This mount supports a read-only WebDAV export."); err != nil {
			return e, err
		}
	}
	if e.Access, err = AskMenu(ask, "Export access", "read", choices...); err != nil {
		return e, err
	}
	if err := e.promptCredential(ask, protocol, credential); err != nil {
		return e, err
	}
	if protocol.name == "ftp" {
		raw, err := ask("Passive ports (empty for automatic, or FIRST-LAST)", "")
		if err != nil {
			return e, err
		}
		if raw != "" {
			first, last, _ := strings.Cut(raw, "-")
			lo, loErr := strconv.ParseUint(first, 10, 16)
			hi, hiErr := strconv.ParseUint(last, 10, 16)
			if loErr != nil || hiErr != nil {
				return e, InvalidConfig("Enter passive ports as FIRST-LAST.")
			}
			e.PassivePorts = &portRange{uint16(lo), uint16(hi)}
		}
	}
	if protocol.keys && e.Access == "read_write" {
		state, err := ask("Multipart state directory (empty to disable)", "")
		if err != nil {
			return e, err
		}
		if state != "" {
			raw, err := ask("Multipart staging budget in bytes", "")
			if err != nil {
				return e, err
			}
			bytes, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return e, InvalidConfig("Enter a positive multipart staging budget in bytes.")
			}
			e.S3.Multipart = &s3MultipartOptions{StateDirectory: state, MaxStagingBytes: bytes}
		}
	}
	return e, nil
}

func (e *Export) promptCredential(ask Prompt, protocol exportProtocol, credential func(exportProtocol, Export) (*CredentialRef, error)) (err error) {
	if protocol.secret == "" {
		return AskFields(ask, Field("Client username", &e.Auth.Username),
			Field("SSH host private key file", &e.HostKeyFile), Field("SSH client public key file", &e.Auth.PublicKeyFile))
	}
	if protocol.keys {
		e.S3 = &S3ExportOptions{Region: DefaultS3Region}
		if err := AskFields(ask, Field("Export bucket", &e.S3.Bucket), Field("Signing region", &e.S3.Region), Field("S3 access key ID", &e.Auth.AccessKeyID)); err != nil {
			return err
		}
	} else if protocol.username {
		if e.Auth.Username, err = ask("Client username", ""); err != nil {
			return err
		}
	}
	e.Auth.Credential, err = credential(protocol, *e)
	if err != nil {
		return err
	}
	cert, err := ask("TLS certificate file (empty for cleartext)", "")
	if err != nil || cert == "" {
		return err
	}
	key, err := ask("TLS private key file", "")
	if err == nil {
		e.TLS = &exportTLS{cert, key}
	}
	return err
}
