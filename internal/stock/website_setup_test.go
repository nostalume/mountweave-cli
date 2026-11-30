package stock

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/chromedp/chromedp"
	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
)

type websiteFixtureDriver struct {
	core.Driver
	rootID  string
	grant   string
	release func() error
	statErr error
}

func (d websiteFixtureDriver) RootID() string { return d.rootID }
func (d websiteFixtureDriver) Close() error   { return d.release() }
func (d websiteFixtureDriver) Stat(context.Context, core.NativeAddress, ...core.ReadSelection) (core.Metadata, error) {
	if d.statErr != nil {
		return core.Metadata{}, d.statErr
	}
	if lease, err := cliapp.AcquireGrant(d.grant, false); err == nil {
		return core.Metadata{}, errors.Join(errors.New("mounted session released its grant lock"), lease.Lock.Close())
	}
	return core.Metadata{Kind: core.Directory}, nil
}

func TestWebsiteMountTransaction(t *testing.T) {
	if !cliapp.ManagedStoreSupported {
		t.Skip("managed storage is unavailable")
	}
	home := isolatedSettingsHome(t)
	config := filepath.Join(t.TempDir(), "mweave.json")
	var candidate, signInProfile string
	signIn := signInWebsite
	t.Cleanup(func() { signInWebsite = signIn })
	signInWebsite = func(_ context.Context, _, profile, entry string, ask cliapp.Prompt, _ io.Writer) error {
		if entry != "https://site.invalid" {
			t.Fatalf("unexpected login entry %q", entry)
		}
		candidate, signInProfile = profile, profile
		return cliapp.Confirm(ask, "Continue?")
	}

	account, rootID := "identity", "folder-42"
	opens, closes := 0, 0
	var duringMount func()
	var statErr error
	expired := errors.New("the website session expired")
	source := websiteSource{ID: "website-fixture", Name: "Fixture", Entry: "https://site.invalid", SignIn: expired,
		Open: func(_ context.Context, _ string, _ []chromedp.ExecAllocatorOption, profile string) (websiteSession, error) {
			if signInProfile != "" && profile != signInProfile {
				t.Fatalf("opened profile %q, want the login profile %q", profile, signInProfile)
			}
			signInProfile = ""
			opens++
			close := func() error { closes++; return nil }
			return websiteSession{
				Account: func(context.Context) (string, error) { return account, nil },
				Close:   close,
				Mount: func(_ context.Context, who, where, expected string, release func() error) (websiteDriver, error) {
					if duringMount != nil {
						duringMount()
					}
					if who != account || where != "/team" || expected != "" && expected != rootID {
						return nil, cliapp.AuthorizationScopeConflict()
					}
					return websiteFixtureDriver{rootID: rootID, grant: filepath.Base(profile), release: release, statErr: statErr}, nil
				},
			}, nil
		},
	}
	app, err := cliapp.NewApp(nil, cliapp.SingleSource(source.ID, source.Name, source.route()))
	if err != nil {
		t.Fatal(err)
	}
	run, save := websiteTestCommands(t, app, config)
	assertGone := func(profile string) {
		t.Helper()
		if _, err := os.Stat(profile); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed transaction retained candidate %q: %v", profile, err)
		}
		missing, err := cliapp.MissingGrant(filepath.Base(profile))
		if err != nil || !missing {
			t.Fatalf("failed transaction published candidate authorization: %v", err)
		}
	}

	run("website-fixture\ny\n/team\nn\n", false, "mount", "add", "/drive")
	assertGone(candidate)
	run("website-fixture\ny\n/team\ny\n", true, "mount", "add", "/drive")
	profile := candidate
	saved := save()
	ref := authRef(t, saved, "/drive")
	if ref != filepath.Base(profile) || opens != 2 || closes != 2 {
		t.Fatalf("unbalanced initial publication: %d opens, %d closes, reference %q", opens, closes, ref)
	}
	run("", true, "stat", "/drive")
	if opens != 3 || closes != 3 {
		t.Fatalf("runtime did not release the session: %d opens, %d closes", opens, closes)
	}
	var grantPath string
	withTestGrant(t, ref, func(lease *cliapp.GrantLease) error {
		grantPath = lease.Path
		return nil
	})

	if out := run("\n\n", true, "mount", "edit"); !strings.Contains(out, "Edit settings") ||
		candidate != profile || opens != 3 || closes != 3 || save().Digest != saved.Digest {
		t.Fatalf("editing ordinary settings reopened the website or changed authorization: %s", out)
	}

	var reconnectDiagnostics bytes.Buffer
	args := []string{"--config", config, "mount", "edit", "/drive", "--reconnect"}
	if code := app.Run(t.Context(), args, nil, io.Discard, &reconnectDiagnostics, false); code != 1 ||
		!strings.Contains(reconnectDiagnostics.String(), "Run this command in a terminal to reconnect") {
		t.Fatalf("noninteractive reconnect: %d, %s", code, &reconnectDiagnostics)
	}

	rootID = "different-folder"
	run("2\ny\n", false, "mount", "edit", "/drive")
	assertGone(candidate)
	if _, err := os.Stat(profile); err != nil || save().Digest != saved.Digest || opens != closes {
		t.Fatalf("rejected root invalidated existing authorization: %v", err)
	}
	rootID = "folder-42"
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	action := cliapp.MountEditAction(config, "/drive")
	if out := run("", true, "mount", "list", "--json"); !strings.Contains(out, "interaction_required") ||
		!strings.Contains(out, "next_action") || opens != closes {
		t.Fatalf("listing did not diagnose the missing profile offline: %s", out)
	}
	if out := run("", false, "ls", "/drive"); !strings.Contains(out, action) || !strings.Contains(out, "interaction_required") {
		t.Fatalf("missing profile did not offer mount edit: %s", out)
	}
	writeFixture(t, profile, nil)
	if out := run("", false, "ls", "/drive"); strings.Contains(out, action) || !strings.Contains(out, "credential_unavailable") {
		t.Fatalf("invalid profile was reported as missing: %s", out)
	}
	if err := os.Remove(profile); err != nil {
		t.Fatal(err)
	}
	run("\ny\n", true, "mount", "edit", "/drive")
	if candidate == profile || save().Digest != saved.Digest || opens != closes {
		t.Fatal("recovery did not preserve the original mount and replace only its profile")
	}
	// A missing grant, or a Windows grant that this user cannot unprotect,
	// requires confirmation of the newly authenticated account.
	unreadable := []byte("fixture grant from a different user")
	if goruntime.GOOS == "windows" {
		writeFixture(t, grantPath, unreadable)
	} else if err := os.Remove(grantPath); err != nil {
		t.Fatal(err)
	}
	if out := run("\ny\nn\n", false, "mount", "edit", "/drive"); !strings.Contains(out, "previous account could not be verified") ||
		save().Digest != saved.Digest {
		t.Fatalf("unverified old authorization did not require consent: %s", out)
	}
	assertGone(candidate)
	run("\ny\ny\n", true, "mount", "edit", "/drive")
	reconnected := save()
	localRef := authRef(t, reconnected, "/drive")
	if localRef == ref || reconnected.Digest != saved.Digest || opens != closes {
		t.Fatal("reconnect should replace only the local binding")
	}
	if goruntime.GOOS == "windows" {
		if content, err := os.ReadFile(grantPath); err != nil || !bytes.Equal(content, unreadable) {
			t.Fatalf("reconnect touched the unreadable grant: %v", err)
		}
	}

	configBytes, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}
	// Reapplying dotfiles can preserve intent with different formatting. The
	// second host signs in independently and keeps those exact public bytes.
	dotfiles := append(configBytes, '\n')
	writeFixture(t, config, dotfiles)
	setSettingsHome(t, t.TempDir())
	if before := opens; !strings.Contains(run("", true, "mount", "list", "--json"), "credential_unavailable") || opens != before {
		t.Fatal("the second host reused the first host's authorization or opened the website")
	}
	run("\ny\ny\n", true, "mount", "edit", "/drive")
	otherRef := authRef(t, save(), "/drive")
	if content, err := os.ReadFile(config); err != nil || !bytes.Equal(content, dotfiles) || otherRef == localRef {
		t.Fatalf("reconnecting the second host changed dotfiles or reused the first host binding: %v", err)
	}
	writeFixture(t, config, dotfiles)
	if authRef(t, save(), "/drive") != otherRef {
		t.Fatal("reapplying dotfiles changed the second host's binding")
	}
	setSettingsHome(t, home)
	writeFixture(t, config, bytes.Replace(dotfiles, []byte("/team"), []byte("/new-team"), 1))
	if before := opens; !strings.Contains(run("", false, "ls", "/drive"), "credential_unavailable") || opens != before {
		t.Fatal("a changed root reused the old binding or opened the website")
	}
	writeFixture(t, config, dotfiles)
	if authRef(t, save(), "/drive") != localRef {
		t.Fatal("restoring the declaration changed the first host's binding")
	}

	statErr = core.Fail(core.UpstreamAccessDenied, expired)
	if out := run("", false, "stat", "/drive/entry"); !strings.Contains(out, action+" --reconnect") ||
		!strings.Contains(out, "interaction_required") {
		t.Fatalf("expired runtime session did not give the existing mount's reconnect command: %s", out)
	}
	statErr = nil
	if out := run("\ny\n", true, "mount", "edit", "/drive", "--reconnect"); !strings.Contains(out, `Edit mount ["2"]`) ||
		authRef(t, save(), "/drive") != localRef || opens != closes {
		t.Fatalf("reconnect was not the default for the original mount: %s", out)
	}
	if published, err := os.ReadFile(config); err != nil || !bytes.Equal(published, dotfiles) {
		t.Fatalf("reconnect replaced the existing public configuration: %v", err)
	}

	concurrent := append(dotfiles, '\n')
	duringMount = func() {
		writeFixture(t, config, concurrent)
	}
	run("website-fixture\ny\n/team\ny\n", false, "mount", "add", "/other")
	assertGone(candidate)
	actual, err := os.ReadFile(config)
	if err != nil || !bytes.Equal(actual, concurrent) || opens != closes {
		t.Fatalf("failed commit changed concurrent settings or retained the session: %v", err)
	}
}
