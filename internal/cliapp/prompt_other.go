//go:build !windows && !linux

package cliapp

func hideTerminalEcho(uintptr) (func() error, error) {
	return nil, hiddenPromptUnavailable()
}
