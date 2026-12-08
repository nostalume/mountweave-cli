//go:build mweave_pool

package stock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	sdk "github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave/drivers/local"
)

func TestPoolMountWorkflow(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"ordinary", "primary", "parity"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	cfg := filepath.Join(dir, "config.json")
	type options struct {
		Root string `json:"root"`
	}
	var opens, live, reads atomic.Int32
	source, err := cliapp.NewSource("fixture", "Closed fixture", nil, func(o options, dir string) (cliapp.PreparedSource, error) {
		return cliapp.PreparedSource{CredentialOrigin: o.Root, OptionalCredential: true, Open: func(context.Context, string) (core.Driver, error) {
			root := o.Root
			if root == "fail" {
				root = "parity"
			}
			d, err := local.New(filepath.Join(dir, root))
			if err != nil {
				return nil, err
			}
			opens.Add(1)
			live.Add(1)
			tracked := &trackedLocal{Driver: d, live: &live, reads: &reads}
			if o.Root == "fail" {
				return tracked, core.Fail(core.UpstreamFailure, nil)
			}
			return tracked, nil
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(source)
	if err != nil {
		t.Fatal(err)
	}
	invoke := func(input string, code int, args ...string) resultForTest {
		t.Helper()
		got := invokeApp(t, app, cfg, input, false, code, append(args, "--json")...)
		if live.Load() != 0 {
			t.Fatalf("%v: leaked %d Pool members", args, live.Load())
		}
		return got
	}
	save := func(opts cliapp.PoolOptions, code int, command ...string) resultForTest {
		t.Helper()
		raw, err := json.Marshal(opts)
		if err != nil {
			t.Fatal(err)
		}
		return invoke(fmt.Sprintf(`{"at":"/pool","driver":%q,"options":%s}`, cliapp.PoolSourceID, raw), code, append(command, "--from", "-")...)
	}
	invoke(`{"at":"/files","driver":"local","options":{"root":"ordinary"}}`, 0, "mount", "add", "--from", "-")
	opts := cliapp.PoolOptions{MetadataPath: "pool.db", CatalogID: "test", CatalogMembers: []string{"a", "b"}, DataShards: 1, ParityShards: 1, ShardBytes: 64, MaxBufferedBytes: 128,
		Members: []cliapp.PoolMember{
			{ID: "a", Identity: "primary", FailureDomain: "a", Driver: "fixture", Options: json.RawMessage(`{"root":"primary"}`)},
			{ID: "b", Identity: "parity", FailureDomain: "b", Driver: "fixture", Options: json.RawMessage(`{"root":"fail"}`)},
		}}
	t.Setenv("MWEAVE_POOL_SHARED", "fixture-password")
	shared := &cliapp.CredentialRef{Kind: "env", Ref: "MWEAVE_POOL_SHARED"}
	opts.Members[0].Credential, opts.Members[1].Credential = shared, shared
	got := save(opts, 1, "mount", "add")
	if got.Error == nil || opens.Load() != 0 {
		t.Fatalf("shared credential reached independent recipients: %+v", got.Error)
	}
	opts.Members[0].Credential, opts.Members[1].Credential = nil, nil
	got = save(opts, 1, "mount", "add")
	if got.Error == nil || got.Error.Code != string(core.UpstreamFailure) || !strings.Contains(got.Error.Message, `"b"`) {
		t.Fatalf("failed member: %+v", got.Error)
	}
	opts.Members[1].Driver = "local"
	opts.Members[1].Options = json.RawMessage(`{"root":"ordinary"}`)
	if got := save(opts, 1, "mount", "add"); got.Error == nil || got.Error.Code != "invalid_config" {
		t.Fatalf("overlapping roots: %+v", got.Error)
	}
	opts.Members[1].Options = json.RawMessage(`{"root":"parity"}`)
	opts.Members[1].Driver = "fixture"
	opts.Members[0].Credential = shared
	save(opts, 0, "mount", "add")
	invoke("striped payload", 0, "put", "-", "/files/item")
	invoke("", 0, "cp", "/files/item", "pool/item")
	invoke("separate", 0, "put", "-", "/pool/item//separate")
	if got := invoke("", 0, "ls", "/pool/item"); !bytes.Contains(got.Result, []byte(`"key":"item//"`)) {
		t.Fatalf("object prefix lost the empty component: %s", got.Result)
	}
	var shellOut, shellDiag bytes.Buffer
	shellInput := strings.NewReader("cd /pool/item//\nls\npwd\ncd ..\npwd\nexit\n")
	if code := app.Run(t.Context(), []string{"--config", cfg, "shell"}, shellInput, &shellOut, &shellDiag, true); code != 0 ||
		shellOut.String() != "separate\n/pool/item//\n/pool/item/\n" || strings.Contains(shellDiag.String(), "not_found") {
		t.Fatalf("object shell: %d, %q, %s", code, &shellOut, &shellDiag)
	}
	invoke("", 0, "stat", "key:/pool:item//separate")
	t.Setenv(shared.Ref, "")
	var out, diag bytes.Buffer
	if exit := app.Run(t.Context(), []string{"--config", cfg, "get", "key:/pool:item", "-"}, nil, &out, &diag, false); exit != 0 ||
		out.String() != "striped payload" || !strings.Contains(diag.String(), `Pool member "a"`) || live.Load() != 0 {
		t.Fatalf("read with missing credential: exit=%d, body=%q, diagnostics=%s, live=%d", exit, out.String(), &diag, live.Load())
	}
	t.Setenv(shared.Ref, "fixture-password")
	opts.Members[1].Offline = true
	save(opts, 0, "mount", "edit", "/pool")
	out.Reset()
	diag.Reset()
	if exit := app.Run(t.Context(), []string{"--config", cfg, "get", "key:/pool:item", "-"}, nil, &out, &diag, false); exit != 0 || out.String() != "striped payload" || live.Load() != 0 {
		t.Fatalf("degraded read: exit=%d, body=%q, diagnostics=%s, live=%d", exit, out.String(), &diag, live.Load())
	}
	if got := invoke("next", 1, "put", "-", "key:/pool:next"); got.Error == nil || got.Error.Code != string(core.UpstreamFailure) ||
		!bytes.Contains(got.Result, []byte(`"effect":"unchanged"`)) {
		t.Fatalf("degraded write: %s, %+v", got.Result, got.Error)
	}
	opts.Members[1].Offline = false
	save(opts, 0, "mount", "edit", "/pool")

	t.Setenv("MWEAVE_TEST_POOL_EXPORT", "fixture")
	t.Setenv("MWEAVE_TEST_POOL_DAV", "dav-fixture")
	invoke("outside export", 0, "put", "-", "pool/repo-other/outside")
	invoke("", 0, "put", "-", "key:/pool:repo/")
	invoke(`{"protocol":"s3","listen":"127.0.0.1:1","root":"/pool/repo","access":"read_write","auth":{"access_key_id":"client-key","credential":{"kind":"env","ref":"MWEAVE_TEST_POOL_EXPORT"}},"s3":{"bucket":"objects","unversioned_delete":true,"multipart":{"state_directory":"parts","max_staging_bytes":33554432}}}`,
		0, "export", "add", "--from", "-")
	davRecord := `{"protocol":"webdav","listen":"127.0.0.1:2","root":"/pool/repo","access":"read_write","auth":{"username":"reader","credential":{"kind":"env","ref":"MWEAVE_TEST_POOL_DAV"}}}`
	if got := invoke(davRecord, 0, "export", "add", "--from", "-", "--dry-run"); !bytes.Contains(got.Result, []byte(`"publication":"create_and_replace"`)) {
		t.Fatalf("Pool WebDAV preview: %s", got.Result)
	}
	invoke(davRecord, 0, "export", "add", "--from", "-")
	saved := authSnapshot(t, cfg)
	for i := range saved.Value.Exports {
		saved.Value.Exports[i].Listen = fmt.Sprintf("127.0.0.%d:0", i+1)
	}
	runtime, err := cliapp.PrepareExports(app, t.Context(), saved, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runtime.Run(ctx) }()
	stop := sync.OnceFunc(func() {
		cancel()
		if err := errors.Join(<-done, runtime.Shutdown(true, time.Second)); err != nil {
			t.Error(err)
		}
	})
	t.Cleanup(stop)
	if live.Load() != 2 {
		t.Fatalf("started export with %d live Pool members", live.Load())
	}
	var locked, diagLocked bytes.Buffer
	if code := app.Run(t.Context(), []string{"--config", cfg, "stat", "key:/pool:item", "--json"}, nil, &locked, &diagLocked, false); code != 1 ||
		!strings.Contains(locked.String(), `"code":"pool_in_use"`) || live.Load() != 2 {
		t.Fatalf("competing open: %d, %s, live=%d", code, &locked, live.Load())
	}
	client := sdk.New(sdk.Options{
		Region: cliapp.DefaultS3Region, BaseEndpoint: aws.String("http://" + runtime.Endpoints[0].Listener.Addr().String()),
		Credentials: credentials.NewStaticCredentialsProvider("client-key", "fixture", ""), UsePathStyle: true, RetryMaxAttempts: 1,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired, HTTPClient: &http.Client{Timeout: 3 * time.Second},
	})
	bucket, key := aws.String("objects"), aws.String("nested")
	if _, err := client.PutObject(ctx, &sdk.PutObjectInput{Bucket: bucket, Key: key, Body: strings.NewReader("object bytes")}); err != nil {
		t.Fatal(err)
	}
	_, err = client.PutObject(ctx, &sdk.PutObjectInput{Bucket: bucket, Key: key, Body: strings.NewReader("wrong"), IfNoneMatch: aws.String("*")})
	var response interface{ HTTPStatusCode() int }
	if !errors.As(err, &response) || response.HTTPStatusCode() != http.StatusPreconditionFailed {
		t.Fatal("exclusive replacement", err)
	}
	page, err := client.ListObjectsV2(ctx, &sdk.ListObjectsV2Input{Bucket: bucket})
	if err != nil || len(page.Contents) != 1 || aws.ToString(page.Contents[0].Key) != *key {
		t.Fatal("scoped prefix listing", page, err)
	}
	upload, err := client.CreateMultipartUpload(ctx, &sdk.CreateMultipartUploadInput{Bucket: bucket, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	part, err := client.UploadPart(ctx, &sdk.UploadPartInput{Bucket: bucket, Key: key, UploadId: upload.UploadId, PartNumber: aws.Int32(1), Body: strings.NewReader("object parts")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.CompleteMultipartUpload(ctx, &sdk.CompleteMultipartUploadInput{Bucket: bucket, Key: key, UploadId: upload.UploadId,
		MultipartUpload: &types.CompletedMultipartUpload{Parts: []types.CompletedPart{{PartNumber: aws.Int32(1), ETag: part.ETag}}}}); err != nil {
		t.Fatal(err)
	}
	before := reads.Load()
	object, err := client.GetObject(ctx, &sdk.GetObjectInput{Bucket: bucket, Key: key, Range: aws.String("bytes=7-11")})
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(object.Body)
	if err := errors.Join(err, object.Body.Close()); err != nil || string(body) != "parts" || aws.ToString(object.ContentRange) != "bytes 7-11/12" {
		t.Fatalf("S3 range: %q, %q, %v", body, aws.ToString(object.ContentRange), err)
	}
	if got := reads.Load() - before; got != 1 {
		t.Fatalf("S3 range opened %d member objects", got)
	}
	dav := func(method, path, value, header, argument string, status int) (string, http.Header) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, "http://"+runtime.Endpoints[1].Listener.Addr().String()+path, strings.NewReader(value))
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth("reader", "dav-fixture")
		if header != "" {
			req.Header.Set(header, argument)
		}
		rsp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(rsp.Body)
		if err := errors.Join(err, rsp.Body.Close()); err != nil || rsp.StatusCode != status {
			t.Fatalf("%s %s: status=%d body=%q error=%v", method, path, rsp.StatusCode, body, err)
		}
		return string(body), rsp.Header
	}
	before = reads.Load()
	if content, _ := dav("PROPFIND", "/", "", "Depth", "1", 207); !strings.Contains(content, "/nested") || strings.Contains(content, "outside") || reads.Load() != before {
		t.Fatal("invalid WebDAV root view", content)
	}
	before = reads.Load()
	if content, headers := dav("GET", "/nested", "", "Range", "bytes=7-11", 206); content != "parts" || headers.Get("Content-Range") != "bytes 7-11/12" || reads.Load()-before != 1 {
		t.Fatal("wrong WebDAV range", content, headers)
	}
	dav("MKCOL", "/dir", "", "", "", 201)
	dav("PUT", "/dir/file", "from WebDAV", "", "", 201)
	viaDAV := aws.String("dir/file")
	found, err := client.GetObject(ctx, &sdk.GetObjectInput{Bucket: bucket, Key: viaDAV})
	if err != nil {
		t.Fatal(err)
	}
	written, err := io.ReadAll(found.Body)
	if err := errors.Join(err, found.Body.Close()); err != nil || string(written) != "from WebDAV" {
		t.Fatalf("S3 bytes after WebDAV PUT: %q, %v", written, err)
	}
	dav("DELETE", "/dir/file", "", "", "", 204)
	dav("PROPFIND", "/dir", "", "Depth", "0", 207)
	if _, err := client.DeleteObject(ctx, &sdk.DeleteObjectInput{Bucket: bucket, Key: key}); err != nil {
		t.Fatal(err)
	}
	stop()
	authProblem(t, invoke("", 1, "stat", "pool/repo/nested"), string(core.NotFound))
	authProblem(t, invoke("", 1, "stat", "pool/repo/dir/file"), string(core.NotFound))
	invoke("", 0, "rm", "pool/item")
	invoke("", 0, "stat", "pool/item//separate")
	invoke("striped payload", 0, "put", "-", "pool/item")
	metadata := filepath.Join(dir, opts.MetadataPath)
	if err := os.Rename(metadata, metadata+".backup"); err != nil {
		t.Fatal(err)
	}
	invoke("", 0, "stat", "key:/pool:item")
	authProblem(t, invoke("", 1, "stat", "pool/repo/nested"), string(core.NotFound))
}

type trackedLocal struct {
	*local.Driver
	live, reads *atomic.Int32
}

func (d *trackedLocal) Open(ctx context.Context, address core.NativeAddress, options core.OpenOptions) (core.Opened, error) {
	d.reads.Add(1)
	return d.Driver.Open(ctx, address, options)
}

func (d *trackedLocal) Close() error {
	d.live.Add(-1)
	return d.Driver.Close()
}
