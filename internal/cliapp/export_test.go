package cliapp_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/cli/host"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave/drivers/local"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type startup struct {
	Result struct {
		Status  string
		Exports []cliapp.EndpointInfo
	}
	Error *cliapp.Problem
}

func TestExportPrivateKeyPaths(t *testing.T) {
	dir := t.TempDir()
	require(t, os.Mkdir(filepath.Join(dir, "files"), 0700))
	saved := cliapp.ConfigSnapshot{Path: filepath.Join(dir, "config.json")}
	require(t, cliapp.DecodeObject([]byte(`{
		"mounts":[{"at":"/files","driver":"local","options":{"root":"files"}}],
		"exports":[
			{"protocol":"http","tls":{"cert_file":"files/cert.pem","key_file":"tls.key"}},
			{"protocol":"sftp","host_key_file":"host.key","auth":{"public_key_file":"files/client.pub"}}
		]
	}`), &saved.Value))
	require(t, cliapp.CheckStorageLocations(saved, true))
	for _, key := range []*string{&saved.Value.Exports[0].TLS.KeyFile, &saved.Value.Exports[1].HostKeyFile} {
		original := *key
		*key = "files/" + original
		if err := cliapp.CheckStorageLocations(saved, true); err == nil || !strings.Contains(err.Error(), "private keys must be outside Local mount roots") {
			t.Errorf("exposed private key %q: %v", original, err)
		}
		*key = original
	}
}

func TestProtocolExports(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	config := filepath.Join(dir, "config.json")
	putFixture(t, filepath.Join(dir, "files/public/report"), []byte("shared"))
	putFixture(t, filepath.Join(dir, "files/private/secret"), []byte("hidden"))
	putFixture(t, filepath.Join(dir, "dav-password"), []byte("sealed-password"))
	putFixture(t, filepath.Join(dir, "api-token"), []byte("sealed-api-token"))
	const ftpPasswordEnv = "MWEAVE_TEST_EXPORT_PASSWORD"
	t.Setenv(ftpPasswordEnv, "")
	require(t, os.Unsetenv(ftpPasswordEnv))
	tlsClient := exportTLSClient(t, dir)
	serverKey := sshKey(t, filepath.Join(dir, "host.key"), 0)
	clientKey := sshKey(t, filepath.Join(dir, "client.key"), 1)
	putFixture(t, filepath.Join(dir, "client.pub"), ssh.MarshalAuthorizedKey(clientKey.PublicKey()))

	var opens, closes, handles, stats atomic.Int32
	source, err := host.NewSource("tree-fixture", "Local fixture", nil, func(o struct {
		Root string `json:"root"`
	}, base string) (host.PreparedSource, error) {
		return host.PreparedSource{Publication: core.PublicationCapabilities{Known: true}, Open: func(context.Context, string) (core.Driver, error) {
			d, err := local.New(filepath.Join(base, o.Root))
			if err != nil {
				return nil, err
			}
			opens.Add(1)
			return &exportTree{d, &closes, &handles, &stats}, nil
		}}, nil
	})
	require(t, err)
	app, err := host.New(source)
	require(t, err)
	run := func(input string, want int, terminal bool, args ...string) (string, string) {
		t.Helper()
		var out, diagnostics bytes.Buffer
		argv := append([]string{"--config", config}, args...)
		if code := app.Run(ctx, argv, strings.NewReader(input), &out, &diagnostics, terminal); code != want {
			t.Fatalf("%v: exit=%d, want %d: %s %s", args, code, want, &out, &diagnostics)
		}
		return out.String(), diagnostics.String()
	}
	run(`{"at":"/files","driver":"tree-fixture","options":{"root":"files"}}`, 0, false, "mount", "add", "--from", "-")
	addresses := reserveAddresses(t, 4)
	dav, api, sshAddr, ftp := addresses[0], addresses[1], addresses[2], addresses[3]
	_, prompts := run("1\n/files/public\n"+dav+"\nreader\n2\ndav-password\n\ny\n", 0, true, "export", "add")
	for _, label := range []string{"Export root", "Local listen address [\"127.0.0.1:8787\"]", "Client username", "Client password", "Credential"} {
		if !strings.Contains(prompts, label) {
			t.Fatalf("missing prompt %q in %s", label, prompts)
		}
	}
	if !strings.Contains(prompts, "read-only WebDAV export") || strings.Contains(prompts, "read_write") {
		t.Fatalf("wizard advertised unsupported writes: %s", prompts)
	}
	if path := filepath.Join(dir, "dav-password"); !strings.Contains(prompts, fmt.Sprintf("Client credential file %q.", path)) {
		t.Fatalf("preview missing config-relative credential path %q in %s", path, prompts)
	}
	if strings.Contains(prompts, "sealed-password") {
		t.Fatal("preview exposes the credential contents")
	}
	run(fmt.Sprintf(`{"protocol":"http","listen":%q,"root":"/files/public","auth":{"credential":{"kind":"file","ref":"api-token"}},"tls":{"cert_file":"cert.pem","key_file":"key.pem"}}`, api), 0, false, "export", "add", "--from", "-")
	run("3\n/files/public\n"+sshAddr+"\n1\nreader\nhost.key\nclient.pub\ny\n", 0, true, "export", "add")
	_, prompts = run("4\n/files/public\n"+ftp+"\n1\nreader\n3\n"+ftpPasswordEnv+"\n1\n\n\ny\n", 0, true, "export", "add")
	if !strings.Contains(prompts, "A missing credential prevents all exports from starting.") {
		t.Fatalf("missing deferred export warning: %s", prompts)
	}
	data, err := os.ReadFile(config)
	require(t, err)
	var stored cliapp.Config
	require(t, json.Unmarshal(data, &stored))
	if ref := stored.Exports[0].Auth.Credential; ref == nil || ref.Ref != "dav-password" {
		t.Fatal("saved export credential must keep its relative path")
	}
	if ssh := stored.Exports[2]; ssh.HostKeyFile != "host.key" || ssh.Auth.PublicKeyFile != "client.pub" {
		t.Fatal("saved SSH keys must keep their relative paths")
	}

	before := opens.Load()
	result, _ := run("", 1, false, "serve", "--json")
	if strings.Contains(result, `"ready"`) || !strings.Contains(result, `"credential_unavailable"`) || !strings.Contains(result, ftpPasswordEnv) || opens.Load() != before {
		t.Fatalf("startup did not reject the missing export credential before opening a source: %s", result)
	}
	assertPortsFree(t, addresses)
	t.Setenv(ftpPasswordEnv, "sealed-password")

	stored.Exports[0].Access = "read_write"
	unsupported, err := json.Marshal(stored)
	require(t, err)
	putFixture(t, config, unsupported)
	result, _ = run("", 1, false, "serve", "--json")
	putFixture(t, config, data)
	if strings.Contains(result, `"ready"`) || !strings.Contains(result, "cannot provide the requested WebDAV publication mode") {
		t.Fatalf("serve admitted a mount without complete publication: %s", result)
	}
	assertPortsFree(t, addresses)

	blocker, err := net.Listen("tcp", api)
	require(t, err)
	defer blocker.Close()
	result, _ = run("", 1, false, "serve", "--json")
	require(t, blocker.Close())
	if strings.Contains(result, `"ready"`) || !strings.Contains(result, `"listener_failed"`) {
		t.Fatalf("partial startup receipt: %s", result)
	}
	assertPortsFree(t, addresses)
	if opens.Load() != closes.Load() {
		t.Fatal("partial bind leaked the mounted source")
	}

	startCtx, stop := context.WithCancel(ctx)
	defer stop()
	read, write := io.Pipe()
	defer read.Close()
	done := make(chan int, 1)
	var diagnostics bytes.Buffer
	startOpens, startStats := opens.Load(), stats.Load()
	go func() {
		done <- app.Run(startCtx, []string{"--config", config, "serve", "--json"}, nil, write, &diagnostics, false)
		_ = write.Close()
	}()
	var ready startup
	timeout := time.AfterFunc(5*time.Second, func() { _ = read.CloseWithError(context.DeadlineExceeded) })
	err = json.NewDecoder(read).Decode(&ready)
	timeout.Stop()
	if err != nil || ready.Error != nil || ready.Result.Status != "ready" || len(ready.Result.Exports) != 4 ||
		!ready.Result.Exports[1].TLS || opens.Load() != startOpens+1 || stats.Load() != startStats+1 {
		t.Fatalf("shared startup: %+v, %v, opens=%d, stats=%d", ready, err, opens.Load()-startOpens, stats.Load()-startStats)
	}

	request := func(method, target, authorization string, status int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, target, strings.NewReader("denied"))
		require(t, err)
		if authorization == "basic" {
			req.SetBasicAuth("reader", "sealed-password")
		} else if authorization == "bearer" {
			req.Header.Set("Authorization", "Bearer sealed-api-token")
		}
		resp, err := tlsClient.Do(req)
		require(t, err)
		body, err := io.ReadAll(resp.Body)
		require(t, errors.Join(err, resp.Body.Close()))
		if resp.StatusCode != status {
			t.Fatalf("%s %s: status %d, want %d: %q", method, target, resp.StatusCode, status, body)
		}
		return string(body)
	}
	if body := request("GET", "http://"+dav+"/report", "basic", 200); body != "shared" {
		t.Fatalf("WebDAV body: %q", body)
	}
	request("GET", "http://"+dav+"/report", "bearer", 401)
	request("PUT", "http://"+dav+"/report", "basic", 403)
	target := "https://" + api + "/api/v1/fs/content?path="
	request("GET", target+url.QueryEscape("/files/private/secret"), "bearer", 403)
	if body := request("GET", target+url.QueryEscape("/files/public/report"), "bearer", 200); body != "shared" {
		t.Fatalf("JSON HTTP body: %q", body)
	}

	connection, err := net.DialTimeout("tcp", sshAddr, time.Second)
	require(t, err)
	defer connection.Close()
	require(t, connection.SetDeadline(time.Now().Add(12*time.Second)))
	conn, messages, requests, err := ssh.NewClientConn(connection, sshAddr, &ssh.ClientConfig{
		User: "reader", Auth: []ssh.AuthMethod{ssh.PublicKeys(clientKey)}, HostKeyCallback: ssh.FixedHostKey(serverKey.PublicKey()),
	})
	require(t, err)
	sshClient := ssh.NewClient(conn, messages, requests)
	defer sshClient.Close()
	files, err := sftp.NewClient(sshClient)
	require(t, err)
	defer files.Close()
	file, err := files.Open("/report")
	require(t, err)
	body, err := io.ReadAll(file)
	require(t, err)
	if string(body) != "shared" || handles.Load() != 1 {
		t.Fatalf("SFTP body and ownership: %q, open handles %d", body, handles.Load())
	}
	checkFTPRead(t, ftp)
	stop()
	select {
	case code := <-done:
		if code != 0 || handles.Load() != 0 || closes.Load() != opens.Load() {
			t.Fatalf("shutdown: exit=%d, handles=%d, opens=%d, closes=%d: %s", code, handles.Load(), opens.Load(), closes.Load(), &diagnostics)
		}
	case <-ctx.Done():
		t.Fatal("exports did not shut down")
	}
	assertPortsFree(t, addresses)
}

type exportTree struct {
	*local.Driver
	closes, handles, stats *atomic.Int32
}

func (d *exportTree) Stat(ctx context.Context, addr core.NativeAddress, opts ...core.ReadSelection) (core.Metadata, error) {
	d.stats.Add(1)
	return d.Driver.Stat(ctx, addr, opts...)
}

func (d *exportTree) Close() error {
	d.closes.Add(1)
	return d.Driver.Close()
}

func (d *exportTree) Open(ctx context.Context, addr core.NativeAddress, opts core.OpenOptions) (core.Opened, error) {
	opened, err := d.Driver.Open(ctx, addr, opts)
	if err == nil && opened.File != nil {
		d.handles.Add(1)
		opened.File = &exportHandle{opened.File, d.handles}
	}
	return opened, err
}

type exportHandle struct {
	core.ReadFile
	count *atomic.Int32
}

func (f *exportHandle) Close() error {
	f.count.Add(-1)
	return f.ReadFile.Close()
}

func checkFTPRead(t *testing.T, address string) {
	t.Helper()
	socket, err := net.DialTimeout("tcp", address, time.Second)
	require(t, err)
	defer socket.Close()
	require(t, socket.SetDeadline(time.Now().Add(5*time.Second)))
	control := textproto.NewConn(socket)
	reply := func(code int) string {
		t.Helper()
		_, line, err := control.ReadResponse(code)
		require(t, err)
		return line
	}
	command := func(line string, code int) string {
		t.Helper()
		require(t, control.PrintfLine("%s", line))
		return reply(code)
	}
	reply(220)
	command("USER reader", 331)
	command("PASS wrong", 530)
	command("PASS sealed-password", 230)
	passive := strings.Split(command("EPSV", 229), "|")
	if len(passive) != 5 {
		t.Fatalf("invalid passive endpoint: %q", passive)
	}
	data, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", passive[3]), time.Second)
	require(t, err)
	defer data.Close()
	require(t, data.SetDeadline(time.Now().Add(5*time.Second)))
	command("RETR report", 150)
	body, err := io.ReadAll(data)
	require(t, err)
	reply(226)
	if string(body) != "shared" {
		t.Fatalf("FTP body: %q", body)
	}
	command("QUIT", 221)
}

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func putFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	require(t, os.MkdirAll(filepath.Dir(path), 0700))
	require(t, os.WriteFile(path, data, 0600))
}

func reserveAddresses(t *testing.T, count int) []string {
	t.Helper()
	addresses := make([]string, 0, count)
	for range count {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		require(t, err)
		defer ln.Close()
		addresses = append(addresses, ln.Addr().String())
	}
	return addresses
}

func assertPortsFree(t *testing.T, addresses []string) {
	t.Helper()
	for _, address := range addresses {
		ln, err := net.Listen("tcp", address)
		if err != nil {
			t.Fatalf("listener still owns %s: %v", address, err)
		}
		require(t, ln.Close())
	}
}

func exportTLSClient(t *testing.T, dir string) *http.Client {
	t.Helper()
	fixture := httptest.NewTLSServer(nil)
	defer fixture.Close()
	cert := fixture.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	require(t, err)
	putFixture(t, filepath.Join(dir, "cert.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw}))
	putFixture(t, filepath.Join(dir, "key.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
	roots := x509.NewCertPool()
	roots.AddCert(fixture.Certificate())
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}, Timeout: 3 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	return client
}

func sshKey(t *testing.T, path string, seed byte) ssh.Signer {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize))
	file, err := ssh.MarshalPrivateKey(key, "")
	require(t, err)
	putFixture(t, path, pem.EncodeToMemory(file))
	signer, err := ssh.NewSignerFromKey(key)
	require(t, err)
	return signer
}
