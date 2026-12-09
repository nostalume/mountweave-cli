package cliapp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPublishCredentialFileProtection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "password")
	publish := func(value string, expected error) {
		t.Helper()
		applied, err := publishCredentialFile(t.Context(), path, []byte(value))
		if applied != (expected == nil) || !errors.Is(err, expected) {
			t.Fatalf("publish: applied=%t err=%v", applied, err)
		}
	}
	publish("initial", nil)
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if control, _, err := descriptor.Control(); err != nil || control&windows.SE_DACL_PROTECTED == 0 {
		t.Fatalf("published file has an inheritable DACL: %v", err)
	}
	publish("collision", fs.ErrExist)
	if data, err := os.ReadFile(path); err != nil || string(data) != "initial" {
		t.Fatalf("exclusive create changed the existing file: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("publication left a staged file: %v", err)
	}
}
