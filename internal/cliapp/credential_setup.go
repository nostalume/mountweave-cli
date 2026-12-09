package cliapp

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

type credentialSelection struct {
	ref      *CredentialRef
	file     *credentialFileChange
	deferred bool
}

func (s *credentialFileChange) clear() {
	if s != nil {
		clear(s.value)
	}
}

type credentialFileChange struct {
	path, target string
	value        []byte
}

func defaultCredentialPath(saved ConfigSnapshot, name string) string {
	if !hostPathsOverlap(saved.entry, saved.Path) {
		// The ordinary relative path would follow the configuration symlink.
		return ""
	}
	dir := "secrets"
	if config := filepath.Base(saved.entry); !strings.EqualFold(config, "config.json") {
		dir = filepath.Join(dir, credentialFileStem(config))
	}
	return filepath.ToSlash(filepath.Join(dir, credentialFileStem(strings.Trim(name, "/"))+".txt"))
}

func credentialFileStem(name string) string {
	stem := strings.Trim(strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '_' || r == '-' {
			return r
		}
		return '-'
	}, name), "-")
	if stem == "" {
		stem = "credential"
	}
	if len(stem) > 48 {
		stem = stem[:48]
	}
	// Also disambiguate names Windows reserves as device names.
	upper := strings.ToUpper(stem)
	if stem != name || strings.Contains("|CON|PRN|AUX|NUL|", "|"+upper+"|") ||
		len(upper) == 4 && (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) {
		digest := sha256.Sum256([]byte(name))
		stem += fmt.Sprintf("-%x", digest[:4])
	}
	return stem
}

func askStaticCredential(ask Prompt, password secretPrompt, saved ConfigSnapshot, suggestedName string,
	prior *CredentialRef, accept func(*CredentialRef) error) (credentialSelection, error) {
	base := filepath.Dir(saved.Path)
	defaultPath := defaultCredentialPath(saved, suggestedName)
	choices := []string{"file", "env"}
	labels := []string{"Enter a file path", "Enter an environment variable name"}
	switch {
	case secretReference(prior):
		choices = append([]string{"keep"}, choices...)
		labels = append([]string{fmt.Sprintf("Keep current %s %q", prior.Kind, prior.Ref)}, labels...)
	case defaultPath != "":
		choices = append([]string{"default"}, choices...)
		labels = append([]string{"Default file · " + defaultPath}, labels...)
	}
	firstChoice := choices[0]
	prompt := "Credential location"
	if firstChoice == "default" {
		prompt = "Credential location (Enter uses the default file)"
	} else if firstChoice == "keep" {
		prompt = "Credential location (Enter keeps the current reference)"
	}
	for {
		choice, err := askMenu(ask, prompt, firstChoice, choices, labels)
		if err != nil {
			return credentialSelection{}, err
		}
		ref := prior
		switch choice {
		case "default":
			ref = &CredentialRef{Kind: "file", Ref: defaultPath}
		case "file", "env":
			label, fallback := "Credential file path", defaultPath
			if choice == "env" {
				label, fallback = "Environment variable name", ""
			}
			ref, err = AskValue(ask, label, fallback, func(name string) (*CredentialRef, error) {
				if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "\x00\r\n") ||
					choice == "env" && strings.ContainsAny(name, "= \t") {
					return nil, InvalidConfig("Enter a valid " + strings.ToLower(label) + ".")
				}
				return &CredentialRef{Kind: choice, Ref: name}, nil
			}, nil)
			if err != nil {
				return credentialSelection{}, err
			}
		}
		if err := accept(ref); err != nil {
			prompt = AppProblem(nil, err).Message + "\nCredential location"
			continue
		}
		value, err := readStaticCredential(ref, base)
		clear(value)
		switch {
		case err == nil:
			if choice == "default" {
				use, err := confirmCredentialLocation(ask, fmt.Sprintf("Credential file %q already exists.", HostPath(base, ref.Ref)), "Use this file")
				if err != nil {
					return credentialSelection{}, err
				}
				if !use {
					continue
				}
			}
			return credentialSelection{ref: ref}, nil
		case !errors.Is(err, fs.ErrNotExist):
			p := credentialReadProblem(ref, base, err)
			prompt = p.Message + "\n" + p.NextAction + "\nCredential location"
			continue
		case ref.Kind == "env":
			later, err := confirmCredentialLocation(ask, fmt.Sprintf("Environment variable %q is not set.", ref.Ref), "Save reference for later")
			if !later && err == nil {
				continue
			}
			return credentialSelection{ref: ref, deferred: later}, err
		}
		path := HostPath(base, ref.Ref)
		target, err := saved.credentialTarget(path)
		if err != nil {
			prompt = AppProblem(nil, err).Message + "\nCredential location"
			continue
		}
		change := &credentialFileChange{path: path, target: target}
		if err := askFilePassword(password, change); err != nil {
			return credentialSelection{}, err
		}
		if len(change.value) == 0 {
			return credentialSelection{ref: ref, deferred: true}, nil
		}
		return credentialSelection{ref: ref, file: change}, nil
	}
}

func confirmCredentialLocation(ask Prompt, message, proceed string) (bool, error) {
	choice, err := askMenu(ask, message+"\nCredential", "back",
		[]string{"continue", "back"}, []string{proceed, "Choose another credential location"})
	return choice == "continue", err
}

func askFilePassword(password secretPrompt, change *credentialFileChange) error {
	label := fmt.Sprintf("Password for %q (hidden, Enter to configure later)", change.target)
	for {
		value, err := password(label)
		if err != nil {
			clear(value)
			return err
		}
		if validCredentialValue(value) || len(value) == 0 {
			change.value = value
			return nil
		}
		clear(value)
		label = "Enter a non-empty single-line password (hidden)"
	}
}

func (s ConfigSnapshot) credentialTarget(path string) (string, error) {
	target, err := resolveHostPath(path)
	lockPath := filepath.Join(filepath.Dir(s.Path), "."+filepath.Base(s.Path)+".mweave.lock")
	if err != nil || hostPathsOverlap(s.Path, target) || hostPathsOverlap(lockPath, target) {
		return "", InvalidConfig("Choose a valid credential file separate from the configuration.")
	}
	return target, nil
}
