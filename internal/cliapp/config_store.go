package cliapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/nostalume/mountweave-cli/internal/filelock"
)

type ConfigSnapshot struct {
	Path   string
	Value  Config
	Digest [32]byte
	exists bool

	entry    string
	bindings func() (map[string]string, error)
}

func LoadConfig(name string) (ConfigSnapshot, error) {
	entry, err := filepath.Abs(name)
	if err != nil {
		return ConfigSnapshot{}, InvalidConfig("The configuration path could not be resolved.")
	}
	name, err = resolveHostPath(entry)
	if err != nil {
		return ConfigSnapshot{}, InvalidConfig("The configuration path could not be resolved.")
	}
	data, exists, err := readStateFile(name, false)
	s := ConfigSnapshot{Path: name, entry: entry, exists: exists, Digest: sha256.Sum256(data)}
	s.bindings = sync.OnceValues(s.loadBindings)
	if err != nil {
		return s, InvalidConfig("The configuration file could not be read.")
	}
	if !exists {
		s.Value = Config{Version: 1, Mounts: []MountRecord{}}
		return s, nil
	}
	if err := DecodeObject(data, &s.Value); err != nil {
		return s, err
	}
	return s, s.Value.validate()
}

func readStateFile(name string, private bool) ([]byte, bool, error) {
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("configuration must be a regular file")
	}
	if private && !privateNonemptyFile(info) {
		return nil, false, GrantUnavailable()
	}
	f, err := openReplaceableFile(name)
	if err != nil {
		if private && errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, true, err
	}
	data, err := io.ReadAll(f)
	return data, true, errors.Join(err, f.Close())
}

func (s ConfigSnapshot) Save(ctx context.Context) (bool, error) {
	if err := s.Value.validate(); err != nil {
		return false, err
	}
	return s.saveValidated(ctx)
}

func (s ConfigSnapshot) saveValidated(ctx context.Context) (applied bool, err error) {
	return s.saveWithCredential(ctx, nil, false)
}

func (s ConfigSnapshot) saveWithCredential(ctx context.Context, change *credentialFileChange, keepConfig bool) (applied bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	lock, err := s.lockUnchanged(ctx, filepath.Join(dir, "."+filepath.Base(s.Path)+".mweave.lock"), false)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	if change != nil {
		published, createErr := s.createCredentialFile(ctx, change)
		if !published || keepConfig {
			return published, createErr
		}
		err = createErr
	}
	if err == nil {
		var data []byte
		data, err = json.MarshalIndent(s.Value, "", "  ")
		if err == nil {
			applied, err = replaceStagedFile(ctx, s.Path, ".mweave-config-*", append(data, '\n'), s.exists)
		}
	}
	if change != nil && !applied {
		return false, errors.Join(&Problem{
			Code: "config_conflict", Message: fmt.Sprintf("The password file %q was saved. The settings could not be committed.", change.target),
			NextAction: "Review the current settings and retry using the existing password file.",
		}, err)
	}
	return applied, err
}

func (s ConfigSnapshot) createCredentialFile(ctx context.Context, change *credentialFileChange) (bool, error) {
	if err := CheckStorageLocations(s, false); err != nil {
		return false, err
	}
	target, err := s.credentialTarget(change.path)
	if err != nil {
		return false, err
	}
	if target != change.target {
		return false, ConfigConflict()
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return false, errors.Join(InvalidConfig("Could not create the credential file directory."), err)
	}
	if current, err := resolveHostPath(change.path); err != nil || current != target {
		return false, ConfigConflict()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	secret := append(change.value, '\n')
	defer clear(secret)
	published, err := publishCredentialFile(ctx, target, secret)
	if published {
		return true, err
	}
	if errors.Is(err, fs.ErrExist) {
		return false, ConfigConflict()
	}
	return false, errors.Join(&Problem{
		Code: "credential_unavailable", Message: fmt.Sprintf("Could not save the password file %q.", target),
		NextAction: "Choose a private writable file or update the credential through its current owner.",
	}, err)
}

func (s ConfigSnapshot) lockUnchanged(ctx context.Context, path string, private bool) (*os.File, error) {
	// Keep the lock file's identity stable while other processes may wait on it.
	lock, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		if private {
			err = GrantUnavailable()
		}
		return nil, err
	}
	if _, err = filelock.Acquire(ctx, lock); err == nil {
		err = s.checkUnchanged()
	} else if !private && err == errors.ErrUnsupported {
		err = &Problem{Code: "unsupported_operation", Message: "Atomic configuration edits are unavailable on this platform."}
	}
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

func (s ConfigSnapshot) checkUnchanged() error {
	target, err := resolveHostPath(s.entry)
	if err != nil || target != s.Path {
		return ConfigConflict()
	}
	current, exists, err := readStateFile(s.Path, false)
	if err != nil {
		return err
	}
	if exists != s.exists || sha256.Sum256(current) != s.Digest {
		return ConfigConflict()
	}
	return nil
}

func replaceStagedFile(ctx context.Context, target, pattern string, data []byte, exists bool) (bool, error) {
	return publishStagedFile(ctx, target, pattern, data, func(stage string) (bool, error) {
		err := replaceConfig(stage, target, exists)
		return err == nil, err
	})
}

// publishStagedFile owns a private file until the native commit consumes it.
func publishStagedFile(ctx context.Context, target, pattern string, data []byte, commit func(string) (bool, error)) (published bool, err error) {
	file, err := os.CreateTemp(filepath.Dir(target), pattern)
	if err != nil {
		return false, err
	}
	return finishStagedFile(ctx, file, data, commit)
}

func finishStagedFile(ctx context.Context, file *os.File, data []byte, commit func(string) (bool, error)) (published bool, err error) {
	stage := file.Name()
	defer func() {
		if !published {
			err = errors.Join(err, os.Remove(stage))
		}
	}()
	if _, err := file.Write(data); err != nil {
		return false, errors.Join(err, file.Close())
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return commit(stage)
}
