package host_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/cli/host"
	localsource "github.com/nostalume/mountweave-cli/cli/source/local"
	"github.com/nostalume/mountweave-cli/internal/filelock"
	"github.com/nostalume/mountweave/drivers/local"
)

type receipt struct {
	Result json.RawMessage
	Error  *struct{ Code string }
}

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type countedDriver struct {
	*local.Driver
	closed *int
}

func (d countedDriver) Close() error {
	*d.closed++
	return d.Driver.Close()
}

func (d countedDriver) EnumerateTrash(_ context.Context, root core.NativeAddress) (core.Iterator, error) {
	if root != core.NativePath("/") {
		return nil, core.Fail(core.InvalidRequest, nil)
	}
	return trashRows{}, nil
}

type trashRows struct{}

func (trashRows) Next(context.Context, int) ([]core.Metadata, error) {
	deleted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return []core.Metadata{
		{Name: "report", Kind: core.File, Recycle: &core.RecycleInfo{OriginalPath: "/archive/report", DeletedAt: &deleted}},
		{Name: "folder", Kind: core.Directory},
	}, io.EOF
}

func (trashRows) Close() error { return nil }

func TestSelectedHost(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	config := filepath.Join(base, "settings.json")
	root, stage := t.TempDir(), t.TempDir()
	require(t, os.WriteFile(filepath.Join(root, "report"), []byte("original"), 0600))
	require(t, os.WriteFile(filepath.Join(base, "credential.txt"), []byte("sealed-value\n"), 0600))
	type options struct {
		Origin string `json:"origin"`
		Broken bool   `json:"broken,omitempty"`
	}
	var opens, closes int
	source, err := host.NewSource("fixture", "Sealed fixture", func(o *options, ask host.Prompt) (err error) {
		o.Origin, err = ask("Origin", o.Origin)
		return err
	}, func(o options, configDir string) (host.PreparedSource, error) {
		if o.Origin == "" || configDir != base {
			return host.PreparedSource{}, fmt.Errorf("invalid options or config directory: %v, %q", o, configDir)
		}
		return host.PreparedSource{CredentialOrigin: o.Origin, Open: func(_ context.Context, secret string) (core.Driver, error) {
			opens++
			if secret != "sealed-value" {
				return nil, fmt.Errorf("unexpected credential")
			}
			d, err := local.New(root, local.Options{StagingDirectory: stage, MaxStagingBytes: 1 << 20})
			if err != nil {
				return nil, err
			}
			var openErr error
			if o.Broken {
				openErr = core.Fail(core.UpstreamFailure, nil)
			}
			return countedDriver{d, &closes}, openErr
		}}, nil
	})
	require(t, err)
	app, err := host.New(source)
	require(t, err)
	invoke := func(input string, terminal bool, want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		got := app.Run(ctx, append([]string{"--config", config}, args...), strings.NewReader(input), &out, &diag, terminal)
		if got != want {
			t.Fatalf("%v: exit=%d, want %d: %s %s", args, got, want, &out, &diag)
		}
		return out.String()
	}
	run := func(input string, want int, args ...string) receipt {
		t.Helper()
		raw := invoke(input, false, want, append(args, "--json")...)
		var result receipt
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatalf("command receipt: %q (%v)", raw, err)
		}
		return result
	}
	effects := func(want int) {
		t.Helper()
		if opens != want || closes != want {
			t.Fatalf("opened %d and closed %d, want %d each", opens, closes, want)
		}
	}
	problem := func(result receipt, want string) {
		t.Helper()
		if result.Error == nil || result.Error.Code != want {
			t.Fatalf("expected %s: %+v %s", want, result.Error, result.Result)
		}
	}
	exported := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(config)
		require(t, err)
		return raw
	}
	record := func(at, origin string, broken bool) string {
		return fmt.Sprintf(`{"at":%q,"driver":"fixture","options":{"origin":%q,"broken":%t},"credential":{"kind":"file","ref":"credential.txt"}}`, at, origin, broken)
	}

	invoke("", true, 0, "mount", "add", "--help")
	run("", 0, "mount", "list")
	effects(0)
	invoke("origin-one\nfile:credential.txt\ny\n", true, 0, "mount", "add", "guided")
	if !bytes.Contains(exported(), []byte(`"ref": "credential.txt"`)) {
		t.Fatal("guided mount did not keep the file credential relative")
	}
	effects(1)
	run(record("/script", "origin-one", false), 0, "mount", "add", "--from", "-")
	if got := invoke("", false, 0, "ls"); got != "guided/\nscript/\n" {
		t.Fatalf("mount root listing: %q", got)
	}
	if got := run("", 0, "ls", "/", "--limit", "1"); !bytes.Contains(got.Result, []byte("\"state\":\"limited\"")) {
		t.Fatalf("root listing limit: %s", got.Result)
	}
	if got := invoke("", false, 0, "mount", "list"); !strings.Contains(got, "/script  ·  fixture\n") {
		t.Fatalf("mount list: %q", got)
	}
	problem(run("", 1, "rm", "-r", "-y", "script/../guided"), "invalid_path")
	problem(run("", 1, "rm", "script/report/"), "invalid_path")
	effects(2)
	before := exported()
	problem(run(record("/other", "another-recipient", false), 1, "mount", "add", "--from", "-"), "credential_scope_conflict")
	problem(run(`{"at":"/script","driver":"fixture","options":{"origin":"a","origin":"b"}}`, 1, "mount", "edit", "/script", "--from", "-"), "invalid_config")
	effects(2)
	problem(run(record("/script", "origin-one", true), 1, "mount", "edit", "script/", "--from", "-"), "upstream_failure")
	effects(3)
	if after := exported(); !bytes.Equal(before, after) || bytes.Contains(after, []byte("sealed-value")) {
		t.Fatal("failed edit changed the saved record or exposed its secret")
	}
	if got := invoke("", false, 0, "get", "script\\report", "-"); got != "original" {
		t.Fatalf("stdout download: %q", got)
	}
	effects(4)
	if got := run("partial", 1, "put", "-", "/script/report", "--replace", "--size", "8"); !bytes.Contains(got.Result, []byte(`"effect":"unchanged"`)) {
		t.Fatalf("failed upload receipt: %s", got.Result)
	}
	raw, err := os.ReadFile(filepath.Join(root, "report"))
	if err != nil || string(raw) != "original" {
		t.Fatalf("failed upload replaced the old body: %q %v", raw, err)
	}
	for _, command := range [][]string{{"put", "-", "/script/report", "--replace", "--json"}, {"ls", "/script", "--json"}} {
		t.Run(command[0]+" blocked stream", func(t *testing.T) {
			reader, writer := io.Pipe()
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			defer context.AfterFunc(ctx, func() { _ = writer.Close() })()
			defer writer.Close()
			var result bytes.Buffer
			var in io.Reader = reader
			var out io.Writer = &result
			if command[0] == "ls" {
				in, out = nil, writer
			}
			args := append([]string{"--config", config, "--timeout", "150ms"}, command...)
			if code := app.Run(ctx, args, in, out, io.Discard, false); code != 1 || ctx.Err() != nil ||
				command[0] == "put" && !strings.Contains(result.String(), `"code":"timeout"`) {
				t.Fatalf("blocked stream did not stop at command timeout: %d %s", code, &result)
			}
		})
	}
	effects(7)
	require(t, os.Mkdir(filepath.Join(root, "目录"), 0700))
	require(t, os.WriteFile(filepath.Join(root, "Plan 2026.txt"), nil, 0600))
	if got := invoke("", false, 0, "ls", "script/"); !strings.Contains(got, "目录/\n") ||
		!strings.Contains(got, "Plan 2026.txt\n") || strings.Contains(got, "\t") {
		t.Fatalf("directory listing: %q", got)
	}
	if got := invoke("", false, 0, "stat", "script/Plan 2026.txt"); !strings.Contains(got, "Path      /script/Plan 2026.txt\nType      file\nSize      0 bytes\n") {
		t.Fatalf("file details: %q", got)
	}
	if got := invoke("", false, 0, "stat", "/"); !strings.Contains(got, "Path      /\nType      directory\n") {
		t.Fatalf("virtual root details: %q", got)
	}
	effects(9)

	for range 2 {
		invoke("", false, 0, "stat", "/script/report")
	}
	effects(11)
	copyPath := filepath.Join(base, "download copy.txt")
	session := "ls\ncd script\nls --limit 1\nstat 'Plan 2026.txt'\n" +
		"get \"Plan 2026.txt\" \"" + copyPath + "\"\nstat 'unterminated\npwd\n" +
		"remove report/\nstat report\ncd ..\npwd\nexit\nstat /guided/report\n"
	got := invoke(session, true, 0, "shell")
	for _, part := range []string{"script/\n", "/script\n", "/\n", "Path      /script/report\n", "Path      /script/Plan 2026.txt\n"} {
		if !strings.Contains(got, part) {
			t.Fatalf("shell missing %q: %q", part, got)
		}
	}
	if strings.Contains(got, "Path      /guided/report\n") {
		t.Fatalf("shell ran a command after exit: %q", got)
	}
	if _, err := os.Stat(copyPath); err != nil {
		t.Fatalf("quoted local download path was changed: %v", err)
	}
	effects(12)

	if got := invoke("pwd\nexit\n", true, 0, "shell", "script"); got != "/script\n" {
		t.Fatalf("shell starting path: %q", got)
	}
	effects(13)

	problem(run("", 1, "trash", "/script/report"), "unsupported_operation")
	if raw, err := os.ReadFile(filepath.Join(root, "report")); err != nil || string(raw) != "original" {
		t.Fatalf("unsupported trash changed the original: %q %v", raw, err)
	}
	run("", 0, "rm", "/script/Plan 2026.txt")
	if _, err := os.Stat(filepath.Join(root, "Plan 2026.txt")); !os.IsNotExist(err) {
		t.Fatalf("rm did not delete the disposable file: %v", err)
	}
	run("", 0, "rmdir", "/script/目录")
	if _, err := os.Stat(filepath.Join(root, "目录")); !os.IsNotExist(err) {
		t.Fatalf("rmdir did not delete the empty directory: %v", err)
	}
	effects(16)

	folder := filepath.Join(root, "目录")
	require(t, os.Mkdir(folder, 0700))
	require(t, os.WriteFile(filepath.Join(folder, "report"), []byte("occupant"), 0600))
	for i, command := range [][]string{
		{"cp", "script/report", "script/目录/"},
		{"put", filepath.Join(root, "report"), "script/目录/"},
	} {
		result := run("", 0, command...)
		name := fmt.Sprintf("/script/目录/report (%d)", i+2)
		var placement struct{ Destination string }
		if err := json.Unmarshal(result.Result, &placement); err != nil || placement.Destination != name {
			t.Fatalf("wrong destination from %s: %s, %v", command[0], result.Result, err)
		}
	}
	problem(run("", 2, "put", "-", "script/目录/"), "usage")
	problem(run("", 1, "mv", "script/report", "script/missing/"), "not_found")
	got = invoke("mv report 目录/\nexit\n", true, 0, "shell", "script")
	if !strings.Contains(got, "/script/目录/report (4)") {
		t.Fatalf("shell did not show the placed file: %q", got)
	}
	for i, want := range []string{"occupant", "original", "original", "original"} {
		name := "report"
		if i > 0 {
			name = fmt.Sprintf("report (%d)", i+1)
		}
		body, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil || string(body) != want {
			t.Fatalf("destination %q has %q, want %q: %v", name, body, want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "report")); !os.IsNotExist(err) {
		t.Fatalf("moved file is still at its source: %v", err)
	}
	effects(20)

	require(t, os.Mkdir(filepath.Join(root, "tree"), 0700))
	require(t, os.Mkdir(filepath.Join(folder, "tree"), 0700))
	require(t, os.WriteFile(filepath.Join(root, "tree", "entry"), []byte("child"), 0600))
	result := run("", 0, "cp", "-r", "script/tree", "script/目录/")
	if !bytes.Contains(result.Result, []byte(`"destination":"/script/目录/tree (2)"`)) {
		t.Fatalf("recursive copy did not report its exact root: %s", result.Result)
	}
	body, err := os.ReadFile(filepath.Join(folder, "tree (2)", "entry"))
	if err != nil || string(body) != "child" {
		t.Fatalf("recursive copy did not place its subtree: %q %v", body, err)
	}

	problem(run("", 2, "rm", "-y", "script/tree/entry"), "usage")
	problem(run("y\n", 1, "rm", "-r", "script/tree"), "interaction_required")
	invoke("\n", true, 1, "rm", "-r", "script/tree")
	problem(run("", 1, "rm", "-r", "/"), "invalid_request")
	problem(run("", 1, "trash", "-r", "script/"), "invalid_request")
	effects(21)
	run(record("/virtual/child", "origin-one", false), 0, "mount", "add", "--from", "-")
	problem(run("", 1, "rm", "-r", "-y", "/virtual"), "invalid_request")
	effects(22)
	problem(run("", 1, "trash", "-r", "script/tree"), "unsupported_operation")
	if _, err := os.Stat(filepath.Join(root, "tree", "entry")); err != nil {
		t.Fatalf("unsupported trash or unconfirmed deletion changed the source: %v", err)
	}
	if result := run("", 0, "rm", "-r", "-y", "script/tree/"); !bytes.Contains(result.Result, []byte(`"relative_path":"/entry"`)) {
		t.Fatalf("recursive deletion omitted its child receipt: %s", result.Result)
	}
	if _, err := os.Stat(filepath.Join(root, "tree")); !os.IsNotExist(err) {
		t.Fatalf("recursive deletion left its source: %v", err)
	}
	if got := invoke("rm -r '目录/tree (2)'\ny\npwd\nexit\n", true, 0, "shell", "/script"); !strings.Contains(got, "Effect: applied\n") || !strings.Contains(got, "/script\n") {
		t.Fatalf("shell did not retain its reader after confirmation: %q", got)
	}
	if _, err := os.Stat(filepath.Join(folder, "tree (2)")); !os.IsNotExist(err) {
		t.Fatalf("shell recursive deletion left its source: %v", err)
	}

	opened := opens
	if got := invoke("", false, 0, "ls", "trash:/"); got != "guided/\nscript/\nvirtual/\n" {
		t.Fatalf("recycle mount topology: %q", got)
	}
	topology := run("", 0, "ls", "trash:/virtual")
	if !bytes.Contains(topology.Result, []byte(`"path":"trash:/virtual/child"`)) || bytes.Contains(topology.Result, []byte(`"address"`)) {
		t.Fatalf("recycle topology names a live address: %s", topology.Result)
	}
	problem(run("", 1, "ls", "trash:script"), "invalid_path")
	problem(run("", 1, "ls", "trash:/script/folder"), "not_found")
	problem(run("", 1, "rm", "trash:/script/report"), "unsupported_operation")
	problem(run("", 1, "cp", "/script/report", "trash:/script/"), "unsupported_operation")
	problem(run("", 1, "get", "trash:/script/report", filepath.Join(base, "unopened")), "unsupported_operation")
	problem(run("", 1, "mount", "remove", "trash:/script"), "invalid_path")
	effects(opened)
	want := "report\tdeleted 2026-01-02T03:04:05Z\toriginal /script/archive/report\nfolder [folder]\toriginal unknown\n"
	if got := invoke("", false, 0, "ls", "trash:/script/"); got != want {
		t.Fatalf("recycle bin records: %q", got)
	}
	limited := run("", 0, "ls", "trash:/script", "--limit", "1")
	if !bytes.Contains(limited.Result, []byte(`"original_path":"/script/archive/report"`)) ||
		!bytes.Contains(limited.Result, []byte(`"state":"limited"`)) ||
		bytes.Contains(limited.Result, []byte(`"name":"folder"`)) || bytes.Contains(limited.Result, []byte(`"address"`)) {
		t.Fatalf("limited recycle bin receipt: %s", limited.Result)
	}
	navigation := "cd virtual\nls\ncd ../script\npwd\nls\ncd ../..\npwd\ncd /\npwd\nexit\n"
	if got := invoke(navigation, true, 0, "shell", "trash:/"); got != "child/\ntrash:/script\n"+want+"trash:/\n/\n" {
		t.Fatalf("shell recycle bin navigation: %q", got)
	}
	effects(opened + 3)

	config = filepath.Join(base, "root.json")
	require(t, os.WriteFile(config, []byte(fmt.Sprintf(`{"version":1,"mounts":[%s]}`, record("/", "origin-one", false))), 0600))
	require(t, os.Mkdir(filepath.Join(root, ".trash"), 0700))
	require(t, os.WriteFile(filepath.Join(root, ".trash", "kept"), []byte("live"), 0600))
	require(t, os.WriteFile(filepath.Join(root, "ls"), []byte("live"), 0600))
	if got := invoke("", false, 0, "ls", "trash:/"); got != strings.Replace(want, "/script/archive/report", "/archive/report", 1) {
		t.Fatalf("root-mounted recycle bin: %q", got)
	}
	if got := invoke("", false, 0, "ls", "/.trash"); got != "kept\n" {
		t.Fatalf("recycle bin shadowed a live path: %q", got)
	}
	problem(run("", 1, "trash", "ls"), "unsupported_operation")
	effects(opened + 6)
}

func TestInteractiveLocalPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	base, err := filepath.EvalSymlinks(t.TempDir())
	require(t, err)
	config := filepath.Join(base, "settings.json")
	root := filepath.Join(base, "files")
	require(t, os.Mkdir(root, 0700))
	require(t, os.WriteFile(filepath.Join(root, "report.txt"), []byte("config directory"), 0600))

	app, err := host.New(localsource.Source())
	require(t, err)
	run := func(input string, terminal bool, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		if code := app.Run(t.Context(), append([]string{"--config", config}, args...), strings.NewReader(input), &out, &diag, terminal); code != 0 {
			t.Fatalf("%v: exit=%d: %s %s", args, code, &out, &diag)
		}
		return out.String() + diag.String()
	}
	if preview := run("files\ny\n", true, "mount", "add", "/documents"); !strings.Contains(preview, fmt.Sprintf("%q", root)) {
		t.Fatalf("resolved local path missing from preview: %q", preview)
	}
	raw, err := os.ReadFile(config)
	require(t, err)
	if !bytes.Contains(raw, []byte(`"root": "files"`)) {
		t.Fatal("local mount did not keep its root relative")
	}
	run("", false, "get", "/documents/report.txt", "retrieved.txt")
	body, err := os.ReadFile("retrieved.txt")
	require(t, err)
	if string(body) != "config directory" {
		t.Fatalf("unexpected downloaded content: %q", body)
	}
	current, err := os.Getwd()
	require(t, err)
	if preview := run("\ny\n", true, "mount", "add", "/current"); !strings.Contains(preview, fmt.Sprintf("%q", current)) {
		t.Fatalf("default local path changed from the working directory: %q", preview)
	}
}

func TestConfigContenders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	type child struct {
		cmd *exec.Cmd
		in  io.WriteCloser
		out *bufio.Reader
	}
	start := func() child {
		t.Helper()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHostWriterProcess$")
		cmd.Env = append(os.Environ(), "MWEAVE_TEST_HOST_CONFIG="+path)
		cmd.Stderr = os.Stderr
		in, err := cmd.StdinPipe()
		require(t, err)
		out, err := cmd.StdoutPipe()
		require(t, err)
		require(t, cmd.Start())
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		})
		c := child{cmd, in, bufio.NewReader(out)}
		if ready, err := c.out.ReadString('\n'); err != nil || ready != "ready\n" {
			t.Fatalf("writer did not load snapshot: %q %v", ready, err)
		}
		return c
	}
	send := func(c child, at string) {
		t.Helper()
		record := fmt.Sprintf(`{"at":%q,"driver":"local","options":{"root":"."}}`, at)
		_, err := io.WriteString(c.in, record)
		require(t, err)
		require(t, c.in.Close())
		if line, err := c.out.ReadString('\n'); err != nil || line != "read\n" {
			t.Fatalf("writer did not consume record: %q %v", line, err)
		}
	}
	finish := func(c child, code int, contains string) {
		t.Helper()
		result, err := io.ReadAll(c.out)
		require(t, err)
		err = c.cmd.Wait()
		if c.cmd.ProcessState == nil || c.cmd.ProcessState.ExitCode() != code || !bytes.Contains(result, []byte(contains)) {
			t.Fatalf("writer exit: %s, %v", result, err)
		}
	}
	winner, stale := start(), start()
	send(winner, "/winner")
	finish(winner, 0, `"effect":"applied"`)
	send(stale, "/stale")
	finish(stale, 1, `"code":"config_conflict"`)

	lock, err := os.OpenFile(filepath.Join(dir, ".settings.json.mweave.lock"), os.O_RDWR, 0600)
	require(t, err)
	defer lock.Close()
	if ok, err := filelock.Try(lock); !ok || err != nil {
		t.Fatalf("hold config commit lock: %v", err)
	}
	interrupted := start()
	send(interrupted, "/interrupted")
	require(t, interrupted.cmd.Process.Kill())
	_ = interrupted.cmd.Wait()
	require(t, lock.Close())
	next := start()
	send(next, "/recovered")
	finish(next, 0, `"effect":"applied"`)
	saved, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(saved, []byte("/winner")) || !bytes.Contains(saved, []byte("/recovered")) ||
		bytes.Contains(saved, []byte("/stale")) || bytes.Contains(saved, []byte("/interrupted")) {
		t.Fatalf("competing writes left %q (%v)", saved, err)
	}
}

type writerInput struct {
	begun bool
}

func (r *writerInput) Read(p []byte) (int, error) {
	if !r.begun {
		fmt.Fprintln(os.Stdout, "ready")
		r.begun = true
	}
	n, err := os.Stdin.Read(p)
	if err == io.EOF {
		fmt.Fprintln(os.Stdout, "read")
	}
	return n, err
}

func TestHostWriterProcess(t *testing.T) {
	path := os.Getenv("MWEAVE_TEST_HOST_CONFIG")
	if path == "" {
		return
	}
	app, err := host.New(localsource.Source())
	require(t, err)
	os.Exit(app.Run(t.Context(), []string{"--config", path, "mount", "add", "--from", "-", "--json"}, &writerInput{}, os.Stdout, os.Stderr, false))
}
