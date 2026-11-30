package cliapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	data, err := json.MarshalIndent(s.Value, "", "  ")
	if err != nil {
		return false, err
	}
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
	return replaceStagedFile(ctx, s.Path, ".mweave-config-*", append(data, '\n'), s.exists)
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
