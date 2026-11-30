package cliapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func (s ConfigSnapshot) bindingPath(create bool) (string, error) {
	dir, err := GrantDirectory(create)
	if err != nil {
		return "", err
	}
	entry := s.entry
	if runtime.GOOS == "windows" {
		entry = strings.ToLower(entry)
	}
	key := sha256.Sum256([]byte(entry))
	return filepath.Join(dir, hex.EncodeToString(key[:])+".bindings"), nil
}

// Only the reviewed mount determines the binding. Deploying the same
// settings with different JSON whitespace or object order keeps it valid.
func bindingKey(m MountRecord) string {
	var options any
	dec := json.NewDecoder(bytes.NewReader(m.Options))
	dec.UseNumber()
	if dec.Decode(&options) != nil {
		options = string(m.Options)
	}
	data, _ := json.Marshal([]any{m.At, m.Driver, m.Connection, options})
	key := sha256.Sum256(data)
	return hex.EncodeToString(key[:])
}

func readBindings(path string) (map[string]string, bool, error) {
	ids := make(map[string]string)
	data, exists, err := readStateFile(path, true)
	if err != nil || exists && DecodeObject(data, &ids) != nil {
		return nil, false, GrantUnavailable()
	}
	return ids, exists, nil
}

func (s ConfigSnapshot) loadBindings() (map[string]string, error) {
	path, err := s.bindingPath(false)
	if errors.Is(err, missingManagedGrant) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ids, _, err := readBindings(path)
	return ids, err
}

// ResolveMount supplies the effective authorization to the existing Driver
// admission path. The configuration snapshot retains the declaration.
func (s ConfigSnapshot) ResolveMount(m MountRecord) (MountRecord, error) {
	if !m.Credential.managed() || m.Credential.Ref != "" {
		return m, nil
	}
	ids, err := s.bindings()
	if err != nil {
		return m, err
	}
	id := ids[bindingKey(m)]
	if id == "" {
		return m, missingManagedGrant
	}
	if !ValidGrantID(id) {
		return m, GrantUnavailable()
	}
	m.Credential = &CredentialRef{Kind: ManagedCredential, Ref: id}
	return m, nil
}

func (s ConfigSnapshot) lockBindings(ctx context.Context) (string, *os.File, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	path, err := s.bindingPath(true)
	if err != nil {
		return "", nil, err
	}
	lock, err := s.lockUnchanged(ctx, path+".lock", true)
	if err != nil {
		return "", nil, err
	}
	return path, lock, nil
}

// LockMountBinding keeps an in-place grant update associated with the
// mount the user selected, even if another process starts a rebind.
func (s ConfigSnapshot) LockMountBinding(ctx context.Context, m MountRecord) (*os.File, error) {
	if !m.Credential.managed() || !ValidGrantID(m.Credential.Ref) {
		return nil, missingManagedGrant
	}
	path, lock, err := s.lockBindings(ctx)
	if err != nil {
		return nil, err
	}
	current, _, err := readBindings(path)
	if err == nil && current[bindingKey(m)] != m.Credential.Ref {
		err = ConfigConflict()
	}
	if err != nil {
		return nil, errors.Join(err, lock.Close())
	}
	return lock, nil
}

// Stage the new binding before publishing its declaration. The old
// declaration can still reach its own binding until the public edit commits.
func (s ConfigSnapshot) saveBinding(ctx context.Context, key, id string, save func() (bool, error)) (applied bool, err error) {
	expected, err := s.bindings()
	if err != nil {
		return false, err
	}
	path, lock, err := s.lockBindings(ctx)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, lock.Close()) }()
	current, exists, err := readBindings(path)
	if err != nil {
		return false, err
	}
	old := current[key]
	if old != expected[key] {
		return false, ConfigConflict()
	}
	if old == id {
		if save == nil {
			return false, nil
		}
		return save()
	}
	write := func(ctx context.Context, exists bool) (bool, error) {
		data, _ := json.Marshal(current)
		return replaceStagedFile(ctx, path, ".mweave-bindings-*", data, exists)
	}
	current[key] = id
	if applied, err = write(ctx, exists); err != nil || save == nil {
		return applied, err
	}
	applied, err = save()
	if !applied {
		if old == "" {
			delete(current, key)
		} else {
			current[key] = old
		}
		_, rollbackErr := write(context.WithoutCancel(ctx), true)
		err = errors.Join(err, rollbackErr)
	}
	return applied, err
}
