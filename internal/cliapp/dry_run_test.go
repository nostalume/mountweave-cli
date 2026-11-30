package cliapp_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
)

func TestDryRunRecords(t *testing.T) {
	dir := t.TempDir()
	config := filepath.Join(dir, "config.json")
	saved := []byte(`{"version":1,"mounts":[{"at":"/saved","driver":"fixture","options":{"origin":"cloud"},"credential":{"kind":"file","ref":"missing-secret"}}]}`)
	putFixture(t, config, saved)
	opened := 0
	forbiddenOpen := func(context.Context, string) (core.Driver, error) {
		opened++
		return nil, errors.New("dry-run opened a source")
	}
	type options struct {
		Origin string `json:"origin"`
	}
	fixture := cliapp.SourceRoute(nil, func(o options, _ string) (cliapp.MountSource, error) {
		return cliapp.MountSource{
			Audience: cliapp.CredentialAudience{Origin: o.Origin}, Open: forbiddenOpen,
			Location: cliapp.MountLocation{Location: "fixture folder", Quote: true},
		}, nil
	})
	website := cliapp.SourceRoute(nil, func(options, string) (cliapp.MountSource, error) {
		return cliapp.MountSource{OpenManaged: forbiddenOpen}, nil
	})
	pool := cliapp.PoolRoute(func(context.Context, cliapp.PoolOptions, bool, []core.Driver) (core.Driver, error) {
		opened++
		return nil, errors.New("dry-run initialized Pool")
	})
	app, err := cliapp.NewApp(nil, cliapp.SingleSource("fixture", "Fixture source", fixture),
		cliapp.SingleSource("website", "Website source", website), cliapp.SingleSource("pool", "Pool", pool))
	require(t, err)

	run := func(args []string, record string, code int, want ...string) {
		t.Helper()
		args = append([]string{"--config", config}, args...)
		var out, diagnostics bytes.Buffer
		got := app.Run(t.Context(), args, strings.NewReader(record), &out, &diagnostics, false)
		if got != code {
			t.Fatalf("%v exit %d, want %d\n%s%s", args, got, code, &out, &diagnostics)
		}
		output := out.String() + diagnostics.String()
		for _, snippet := range want {
			if !strings.Contains(output, snippet) {
				t.Errorf("%v missing %q in %s", args, snippet, output)
			}
		}
		if strings.Contains(output, "missing-secret") || strings.Contains(output, "export-secret") {
			t.Errorf("%v exposed a credential reference: %s", args, output)
		}
	}

	add := []string{"mount", "add", "--from", "-", "--dry-run", "--json"}
	run(add, `{"at":"/web","driver":"website","options":{},"credential":{"kind":"managed"}}`, 0,
		`"at":"/web"`, `"effect":"unchanged"`, `"dry_run":true`, `"pending_checks":`)
	run(add, `{"at":"/pool","driver":"pool","options":{"metadata_path":"pool.db","data_shards":1,"parity_shards":1,"shard_bytes":4096,"max_buffered_bytes":8192,
		"members":[{"id":"member","identity":"fixture","failure_domain":"example","driver":"fixture","options":{"origin":"cloud"},"credential":{"kind":"file","ref":"missing-secret"}}]}}`, 0,
		`"at":"/pool"`, "Pool metadata and member availability")
	run(add, `{"at":"/saved/nested","driver":"website","options":{},"credential":{"kind":"managed"}}`, 1, `"code":"config_conflict"`)
	run(add, `{"at":"/new","driver":"fixture","options":{"origin":"other"},"credential":{"kind":"file","ref":"missing-secret"}}`, 1, `"code":"credential_scope_conflict"`)
	run([]string{"mount", "edit", "/saved", "--from", "-", "--dry-run"},
		`{"at":"/saved","driver":"fixture","options":{"origin":"cloud"}}`, 0,
		"Review mount", "Mount path      \"/saved\"", "Source location \"fixture folder\"", "Pending")
	run([]string{"mount", "add", "--dry-run", "--json"}, "", 2, "--dry-run requires --from")

	record := filepath.Join(dir, "export.json")
	putFixture(t, record, []byte(`{"protocol":"http","root":"/saved","listen":"127.0.0.1:8787","auth":{"credential":{"kind":"file","ref":"export-secret"}}}`))
	run([]string{"export", "add", "--from", record, "--dry-run", "--json"}, "", 0,
		`"root":"/saved"`, `"access":"read"`, `"effect":"unchanged"`, "Listener binding")
	contents, err := os.ReadFile(config)
	require(t, err)
	entries, err := os.ReadDir(dir)
	require(t, err)
	if opened != 0 || !bytes.Equal(contents, saved) || len(entries) != 2 {
		t.Fatalf("dry run had effects: %d opens, config changed %t, files %v", opened, !bytes.Equal(contents, saved), entries)
	}
}
