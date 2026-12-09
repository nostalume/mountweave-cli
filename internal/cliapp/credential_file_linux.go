package cliapp

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

func publishCredentialFile(ctx context.Context, target string, value []byte) (bool, error) {
	dir := filepath.Dir(target)
	file, err := os.CreateTemp(dir, ".credential-*")
	if err != nil {
		return false, err
	}
	info, err := file.Stat()
	if err == nil && !privateGrantFile(info, 0600) {
		err = fs.ErrPermission
	}
	if err != nil {
		return false, errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	return finishStagedFile(ctx, file, value, func(stage string) (bool, error) {
		if err := publishNewFile(stage, target); err != nil {
			return false, err
		}
		return true, syncGrantDirectory(dir)
	})
}
