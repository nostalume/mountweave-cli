package cliapp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/nostalume/mountweave"
)

type interruptTestDriver struct {
	core.Driver
	started chan struct{}
	closes  int
}

func (d *interruptTestDriver) Stat(ctx context.Context, target core.NativeAddress, _ ...core.ReadSelection) (core.Metadata, error) {
	if target.Value() == "/blocked" {
		close(d.started)
		<-ctx.Done()
		return core.Metadata{}, ctx.Err()
	}
	return core.Metadata{Name: "ready", Kind: core.File}, nil
}

func (d *interruptTestDriver) Close() error {
	d.closes++
	return nil
}

func TestAddressDefaultNamespaces(t *testing.T) {
	tree := SourceRoute(nil, func(struct{}, string) (MountSource, error) { return MountSource{}, nil })
	keys := tree
	keys.DefaultNamespace = core.KeyNamespace
	app, err := NewApp(nil, SingleSource("objects", "Objects", keys), SingleSource("dual", "Dual", tree))
	if err != nil {
		t.Fatal(err)
	}
	saved := ConfigSnapshot{Value: Config{Mounts: []MountRecord{{At: "/team/books", Driver: "objects"}, {At: "/team/books-old", Driver: "dual"}}}}
	for _, tc := range []struct {
		input            string
		listing, grouped bool
		want             core.Address
	}{
		{"team/books/item//a%2F", false, false, core.Key("/team/books", "item//a%2F")},
		{"/team/books/item", true, true, core.Prefix("/team/books", "item/")},
		{"/team/books-old/item", false, false, core.Path("/team/books-old/item")},
		{"key:/team/books-old:item", true, false, core.Prefix("/team/books-old", "item")},
	} {
		got, view, err := app.fileAddress(saved, tc.input, "", tc.listing)
		grouped := view == groupedKeyView
		if err != nil || got != tc.want || grouped != tc.grouped {
			t.Fatalf("%q: %v, grouped=%t, %v", tc.input, got, grouped, err)
		}
	}
}

func TestShellInterruptLeavesMountOpen(t *testing.T) {
	driver := &interruptTestDriver{started: make(chan struct{})}
	opens := 0
	fixture, err := NewSource("shell-fixture", "Shell fixture", nil, func(struct{}, string) (PreparedSource, error) {
		return PreparedSource{Open: func(context.Context, string) (core.Driver, error) {
			opens++
			if opens == 1 {
				return nil, core.Fail(core.UpstreamTimeout, nil)
			}
			return driver, nil
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	app, err := NewApp(nil, fixture)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := LoadConfig(filepath.Join(t.TempDir(), "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	saved.Value.Mounts = []MountRecord{{At: "/fixture", Driver: "shell-fixture", Options: json.RawMessage("{}")}}
	var out, diagnostics bytes.Buffer
	interrupts := make(chan os.Signal, 1)
	ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
	defer stop()
	done := make(chan int, 1)
	go func() {
		input := strings.NewReader("help\nls /\nstat /fixture/ready\nls /\nstat /fixture//ready\nstat /fixture/blocked\nstat /fixture/ready\nexit\n")
		done <- app.runShell(ctx, saved, arguments{}, input, &out, &diagnostics, interrupts)
	}()
	select {
	case <-driver.started:
		interrupts <- os.Interrupt
	case <-ctx.Done():
		t.Fatal("shell did not start the blocked file operation")
	}
	select {
	case code := <-done:
		if code != 0 || opens != 2 || driver.closes != 1 || strings.Count(out.String(), "/fixture/ready") != 1 ||
			strings.Count(out.String(), "fixture/\n") != 2 || !strings.Contains(out.String(), shellExitHelp) ||
			!strings.Contains(diagnostics.String(), "upstream_timeout:") ||
			!strings.Contains(diagnostics.String(), "cancelled:") || !strings.Contains(diagnostics.String(), "invalid_path:") {
			t.Fatalf("shell did not recover using the same mount: code=%d opens=%d closes=%d\n%s\n%s",
				code, opens, driver.closes, &out, &diagnostics)
		}
	case <-ctx.Done():
		t.Fatal("shell did not finish after interrupt")
	}
}

func TestCommandOptionScope(t *testing.T) {
	app, err := NewApp(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		command, shown, hidden, rejected string
		inShell                          bool
	}{
		{"mount add", "configuration record for this command", "", "", false},
		{"export add", "configuration record for this command", "", "", false},
		{"version", "--json", "--config", "--config other.json", false},
		{"mount", "", "", "--timeout 1s", false},
		{"mount list", "--config", "--timeout", "--timeout 1s", false},
		{"ls", "trash:/", "Defaults to /", "", true},
		{"serve", "--json", "--timeout", "--timeout 1s", false},
		{"shell", "--config", "--json", "--json", false},
		{"shell", shellExitHelp, "", "", false},
		{"put", "FILE|-", "", "", false},
		{"put", "Usage: put FILE ADDRESS", "--size", "--size 3", true},
		{"get", "--timeout", "--config", "--config other.json", true},
	} {
		args := strings.Fields(check.command)
		cmd, err := parse(append(args, "--help"), check.inShell)
		if err != nil {
			t.Fatal(err)
		}
		help := app.helpText(cmd, check.inShell)
		if !strings.Contains(help, check.shown) || check.hidden != "" && strings.Contains(help, check.hidden) {
			t.Errorf("%s help did not reflect option scope\n%s", check.command, help)
		}
		if check.rejected != "" {
			flags := strings.Fields(check.rejected)
			if _, err := parse(append(append(args, "--help"), flags...), check.inShell); err == nil || !strings.Contains(err.Error(), flags[0]) {
				t.Errorf("%s unexpectedly accepted %s: %v", check.command, check.rejected, err)
			}
		}
	}

	var out, diagnostics bytes.Buffer
	// Shell help and command results use the same JSON envelope.
	input := strings.NewReader("get --help --json\nget /sample -\nexit\n")
	if code := app.runShell(t.Context(), ConfigSnapshot{}, arguments{}, input, &out, &diagnostics, nil); code != 0 {
		t.Fatalf("shell exit: %d", code)
	}
	var result struct{ Result string }
	if err := json.Unmarshal(out.Bytes(), &result); err != nil ||
		!strings.HasPrefix(result.Result, "Usage: get ADDRESS FILE") ||
		!strings.Contains(diagnostics.String(), "Use a local file path for transfers in shell.") {
		t.Fatalf("shell help or stream rejection: %s\n%s", &out, &diagnostics)
	}
}
