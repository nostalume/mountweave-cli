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
	saved := []byte(`{"version":1,"mounts":[{"at":"/saved","driver":"fixture","options":{"origin":"cloud"},"credential":{"kind":"file","ref":"missing-secret"}},{"at":"/keys","driver":"keys","options":{"origin":"keys"}}]}`)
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
		known := o.Origin == "keys"
		return cliapp.MountSource{
			Audience: cliapp.CredentialAudience{Origin: o.Origin}, Open: forbiddenOpen,
			Location:    cliapp.MountLocation{Location: "fixture folder", Quote: true},
			Publication: core.PublicationCapabilities{Known: known, Create: known, Replace: known, ObserveTarget: known},
		}, nil
	})
	keys := fixture
	keys.DefaultNamespace = core.KeyNamespace
	website := cliapp.SourceRoute(nil, func(options, string) (cliapp.MountSource, error) {
		return cliapp.MountSource{OpenManaged: forbiddenOpen}, nil
	})
	pool := cliapp.PoolRoute(func(context.Context, cliapp.PoolOptions, bool, []cliapp.PoolBinding) (core.Driver, error) {
		opened++
		return nil, errors.New("dry-run initialized Pool")
	}, core.PublicationCapabilities{})
	app, err := cliapp.NewApp(nil, cliapp.SingleSource("fixture", "Fixture source", fixture),
		cliapp.SingleSource("website", "Website source", website), cliapp.SingleSource("pool", "Pool", pool),
		cliapp.SingleSource("keys", "Key source", keys))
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
	run(add, `{"at":"/pool","driver":"pool","options":{"metadata_path":"pool.db","catalog_id":"example","catalog_members":["a","b"],"data_shards":1,"parity_shards":1,"shard_bytes":4096,"max_buffered_bytes":8192,
		"members":[{"id":"a","identity":"fixture","failure_domain":"example","driver":"fixture","options":{"origin":"cloud"},"credential":{"kind":"file","ref":"missing-secret"}},{"id":"b","identity":"second","failure_domain":"second","driver":"fixture","options":{"origin":"second"},"credential":{"kind":"env","ref":"MWEAVE_TEST_OTHER"}}]}}`, 0,
		`"at":"/pool"`, "Pool catalog and member availability")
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
	dav := []string{"export", "add", "--from", "-", "--dry-run", "--json"}
	item := `{"protocol":"webdav","root":"/keys/books","listen":"127.0.0.1:8787","access":"read_write","auth":{"username":"reader","credential":{"kind":"file","ref":"export-secret"}}}`
	run(dav, item, 1, `"code":"invalid_config"`, "read-only WebDAV export")
	run(dav, strings.Replace(item, "/keys/books", "/saved/books", 1), 0, `"publication":"pending"`)
	putFixture(t, filepath.Join(dir, "missing-secret"), []byte("fixture"))
	require(t, os.Link(filepath.Join(dir, "missing-secret"), filepath.Join(dir, "alias-secret")))
	run(add, `{"at":"/new","driver":"fixture","options":{"origin":"other"},"credential":{"kind":"file","ref":"alias-secret"}}`,
		1, `"code":"credential_scope_conflict"`)
	contents, err := os.ReadFile(config)
	require(t, err)
	entries, err := os.ReadDir(dir)
	require(t, err)
	if opened != 0 || !bytes.Equal(contents, saved) || len(entries) != 4 {
		t.Fatalf("dry run had effects: %d opens, config changed %t, files %v", opened, !bytes.Equal(contents, saved), entries)
	}
}
