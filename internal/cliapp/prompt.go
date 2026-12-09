package cliapp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

type secretPrompt func(label string) ([]byte, error)

// Main owns this terminal. Only the reader is available to the wizard so
// stream cancellation does not close the handle before mode restoration.
type consoleInput struct {
	io.Reader
	fd uintptr
}

func promptInput(in io.Reader, out io.Writer) Prompt {
	ask, _ := setupPrompts(context.Background(), in, out)
	return ask
}

func setupPrompts(ctx context.Context, in io.Reader, out io.Writer) (Prompt, secretPrompt) {
	input := bufio.NewReader(in)
	read := func(label string, hidden bool) ([]byte, error) {
		if _, err := fmt.Fprint(out, label+": "); err != nil {
			return nil, err
		}
		if hidden {
			defer fmt.Fprintln(out)
		}
		line, err := input.ReadBytes('\n')
		if err == io.EOF && len(line) != 0 {
			err = nil
		}
		return bytes.TrimSuffix(bytes.TrimSuffix(line, []byte{'\n'}), []byte{'\r'}), err
	}
	ask := func(label, current string) (string, error) {
		if current != "" {
			label += fmt.Sprintf(" [%q]", current)
		}
		line, err := read(label, false)
		if err != nil {
			return "", err
		}
		if len(line) == 0 {
			return current, nil
		}
		return string(line), nil
	}
	hidden := func(label string) (secret []byte, err error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if console, ok := in.(consoleInput); ok {
			restore, hideErr := hideTerminalEcho(console.fd)
			if hideErr != nil {
				return nil, hideErr
			}
			// Keep echo disabled until the read ends, even after a deadline.
			defer func() {
				if restoreErr := restore(); restoreErr != nil {
					clear(secret)
					secret, err = nil, errors.Join(err, restoreErr)
				}
			}()
		} else if file, ok := in.(*os.File); ok {
			terminal, err := borrowedTerminal(file)
			if err != nil {
				return nil, err
			}
			if terminal {
				return nil, hiddenPromptUnavailable()
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		secret, err = read(label, true)
		if ctxErr := ctx.Err(); ctxErr != nil {
			err = ctxErr
		}
		if err != nil {
			clear(secret)
			return nil, err
		}
		return secret, nil
	}
	return ask, hidden
}

func borrowedTerminal(file *os.File) (bool, error) {
	handle, err := file.SyscallConn()
	if err != nil {
		return false, err
	}
	var terminal bool
	err = handle.Control(func(fd uintptr) { terminal = term.IsTerminal(int(fd)) })
	return terminal, err
}

func hiddenPromptUnavailable() error {
	return &Problem{Code: "interaction_required", Message: "Hidden input is unavailable on this terminal.",
		NextAction: "Use an existing credential file or set an environment variable before setup."}
}
