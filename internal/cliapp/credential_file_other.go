//go:build !linux && !windows

package cliapp

import (
	"context"
	"errors"
)

func publishCredentialFile(context.Context, string, []byte) (bool, error) {
	return false, errors.ErrUnsupported
}
