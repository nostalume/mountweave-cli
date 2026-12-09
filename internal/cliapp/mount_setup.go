package cliapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	core "github.com/nostalume/mountweave"
)

func (l MountLocation) Review(out io.Writer, source, at, account, verification string) error {
	if l.Quote {
		l.Location = strconv.Quote(l.Location)
	}

	var review strings.Builder
	fmt.Fprintf(&review, "\nReview mount\n  Source          %s\n  Mount path      %q\n", source, at)
	for _, field := range [...]struct{ name, value string }{
		{"Source location", l.Location}, {"Access", l.Access}, {"Account", displayText(account)}, {"Verification", verification},
	} {
		if field.value != "" {
			fmt.Fprintf(&review, "  %-15s %s\n", field.name, field.value)
		}
	}
	_, err := io.WriteString(out, review.String())
	return err
}

func (l MountLocation) Confirm(ask Prompt, out io.Writer, source, at, account, verification string) error {
	if err := l.Review(out, source, at, account, verification); err != nil {
		return err
	}
	return Confirm(ask, "Save mount?")
}

func ConfirmRestoredBinding(ask Prompt, out io.Writer, at string) error {
	if _, err := fmt.Fprintf(out, "The new authorization can open the saved folder for %q. The previous account could not be verified.\n", at); err != nil {
		return err
	}
	return Confirm(ask, "Bind this mount to the newly authorized account?")
}

type mountCandidate struct {
	record             MountRecord
	source             MountSource
	fresh              *OAuthGrant
	file               *credentialFileChange
	open               sourceOpener
	deferredCredential bool
	sameKeyFile        bool
}

func (app *App) readMountRecord(ctx context.Context, name string, prior MountRecord, priorRoute *Route, base string, in io.Reader) (mountCandidate, error) {
	var candidate mountCandidate
	m := &candidate.record
	data, err := readRecord(ctx, name, in)
	if err != nil {
		return candidate, err
	}
	if err := DecodeObject(data, m); err != nil {
		return candidate, err
	}
	if err := validateRecord(*m); err != nil {
		return candidate, err
	}
	candidate.source, err = PrepareMountSource(app, *m, base)
	src := &candidate.source
	if err != nil || m.Credential != nil || prior.Credential == nil ||
		m.Driver != prior.Driver || src.Route != priorRoute || (src.Audience.Origin == "" && !src.OptionalCredential) {
		return candidate, err
	}
	if src.references().optional {
		var edit struct {
			Credential json.RawMessage `json:"credential"`
		}
		if err := json.Unmarshal(data, &edit); err != nil || edit.Credential != nil {
			return candidate, err // An explicit null clears the optional reference.
		}
	}
	if src.KeyFile == "" || bytes.Equal(prior.Options, m.Options) {
		m.Credential = prior.Credential
	} else if old, err := priorRoute.prepareMount(&prior.Options, base, nil); err == nil && old.Audience == src.Audience {
		m.Credential, candidate.sameKeyFile = prior.Credential, old.KeyFile == src.KeyFile
	}
	return candidate, err
}

func stageMount(saved ConfigSnapshot, prior, m MountRecord) (ConfigSnapshot, error) {
	if MountPathConflicts(saved.Value.Mounts, m.At, prior.At) {
		return saved, ConfigConflict()
	}
	if prior.At == "" {
		saved.Value.Mounts = append(saved.Value.Mounts, m)
	} else {
		index := slices.IndexFunc(saved.Value.Mounts, func(item MountRecord) bool { return item.At == prior.At })
		if index < 0 {
			return saved, ConfigConflict()
		}
		saved.Value.Mounts = slices.Clone(saved.Value.Mounts)
		saved.Value.Mounts[index] = m
	}
	// Resolve export conflicts before the new destination can receive a probe.
	return saved, saved.Value.validate()
}

func (app *App) previewMount(ctx context.Context, saved ConfigSnapshot, prior MountRecord, name string, in io.Reader) (any, string, error) {
	base := filepath.Dir(saved.Path)
	priorRoute, _ := app.mountRoute(prior)
	candidate, err := app.readMountRecord(ctx, name, prior, priorRoute, base, in)
	if err != nil {
		return nil, "", err
	}
	m, src := candidate.record, candidate.source
	next, err := stageMount(saved, prior, m)
	if err != nil {
		return nil, "", err
	}
	if err := CheckStorageLocations(next, true); err != nil {
		return nil, "", err
	}
	if _, err := admitMount(app, m, src, saved, saved.credentialDeclarations().all); err != nil {
		return nil, "", err
	}
	if src.pool != nil {
		if _, err := app.preparePool(*src.pool, next, m.At, next.credentialDeclarations(prior).all); err != nil {
			return nil, "", err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	id, method := m.SavedSource()
	result := struct {
		MountReceipt
		DryRun        bool     `json:"dry_run"`
		Source        string   `json:"source"`
		Connection    string   `json:"connection,omitempty"`
		Location      string   `json:"location,omitempty"`
		Access        string   `json:"access,omitempty"`
		PendingChecks []string `json:"pending_checks"`
	}{
		MountReceipt: MountReceipt{m.At, core.Unchanged.String()}, DryRun: true, Source: id, Connection: method,
		Location: src.Location.Location, Access: src.Location.Access, PendingChecks: []string{"Source availability and location"},
	}
	if m.Credential != nil {
		result.PendingChecks = append(result.PendingChecks, "Credential availability and permissions")
	}
	if src.pool != nil {
		result.PendingChecks = append(result.PendingChecks, "Pool catalog and member availability")
	}
	var out strings.Builder
	out.WriteString("Dry run. Configuration unchanged.\n")
	_ = src.Location.Review(&out, app.sources[id].label, m.At, "", "Pending "+strings.Join(result.PendingChecks, ", "))
	return result, out.String(), nil
}

func (app *App) promptMount(ctx context.Context, at string, prior MountRecord, r *Route, saved ConfigSnapshot, ask Prompt, password secretPrompt, out io.Writer) (mountCandidate, error) {
	m := prior
	if prior.Driver == "" {
		heading := "Add mount\nChoose a source, then where it should appear in mweave."
		if at != "" {
			if MountPathConflicts(saved.Value.Mounts, at, "") {
				return mountCandidate{}, ConfigConflict()
			}
			heading = fmt.Sprintf("Add mount %q", at)
		}
		if _, err := fmt.Fprintln(out, heading+"\n"); err != nil {
			return mountCandidate{}, err
		}
		source, err := app.promptSource(ask, out)
		if err != nil {
			return mountCandidate{}, err
		}
		m.At, m.Driver = at, source
	}
	if prior.Driver != "" || m.At == "" {
		at, err := AskValue(ask, "Mount path (for example /photos)", m.At, func(path string) (string, error) {
			at := mountedPath(path, true)
			switch {
			case strings.TrimSpace(path) == "" || core.ValidatePath(at) != nil:
				return "", InvalidConfig("Enter a valid mount path.")
			case MountPathConflicts(saved.Value.Mounts, at, prior.At):
				return "", InvalidConfig("That path overlaps an existing mount.")
			}
			return at, nil
		}, nil)
		if err != nil {
			return mountCandidate{}, err
		}
		m.At = at
	}
	id, _ := m.SavedSource()
	choice := app.sources[id]
	heading := "Connect to " + choice.label
	if prior.Driver != "" {
		heading = "Edit " + choice.label + " settings"
	}
	if _, err := fmt.Fprintf(out, "\n%s\n", heading); err != nil {
		return mountCandidate{}, err
	}
	var connection SourceConnection
	if prior.Driver == "" {
		connections := slices.DeleteFunc(slices.Clone(choice.connections), func(c SourceConnection) bool { return !c.guided() })
		if len(connections) == 0 {
			return mountCandidate{}, unavailableSource()
		}
		connection = connections[0]
		if len(connections) > 1 {
			methods := make([]string, 0, len(connections))
			labels := make([]string, 0, len(connections))
			for _, item := range connections {
				methods = append(methods, item.Method)
				labels = append(labels, fmt.Sprintf("%-8s %s", item.Method, item.Label))
			}
			method, err := askMenu(ask, "Connection", connection.Method, methods, labels)
			if err != nil {
				return mountCandidate{}, err
			}
			connection = connections[slices.Index(methods, method)]
		}
		m.Connection, m.Options = connection.Method, connection.Defaults
		r = connection.Route
	}
	if r.Setup != nil {
		return mountCandidate{record: m, source: MountSource{Route: r}}, nil
	}
	if connection.SetupHint != "" {
		if _, err := fmt.Fprintln(out, connection.SetupHint); err != nil {
			return mountCandidate{}, err
		}
	}
	preparePrompt := ask
	base := filepath.Dir(saved.Path)
	var src MountSource
	var fresh *OAuthGrant
	var err error
	if r.managed.available() && prior.Driver == "" && ManagedStoreSupported {
		if r.managed.ConfigureBeforeGrant {
			src, err = r.prepareMount(&m.Options, base, ask)
			if err != nil {
				return mountCandidate{}, err
			}
		}
		var scopes []string
		if r.managed.ChooseScopes != nil {
			scopes, err = r.managed.ChooseScopes(ask)
		} else {
			scopes, err = r.managed.requiredScopes(m.Options)
		}
		if err != nil {
			return mountCandidate{}, err
		}
		selected, err := r.managed.selectGrant(ctx, base, ask, out, scopes, OAuthGrant{}, !r.managed.ManagedOnly, false)
		if err != nil {
			return mountCandidate{}, err
		}
		m.Credential, fresh = selected.ref, selected.fresh
		if m.Credential != nil && r.managed.ChooseRoot != nil {
			m.Options, err = r.managed.ChooseRoot(ctx, m.Options, m.Credential, fresh, scopes, ask)
			if err != nil {
				return mountCandidate{}, err
			}
			preparePrompt = nil
		}
	}
	if !r.Interactive {
		return mountCandidate{}, sourceNeedsRecord()
	}
	if src.Route == nil {
		src, err = r.prepareMount(&m.Options, base, preparePrompt)
		if err != nil {
			return mountCandidate{}, err
		}
	}
	keepManaged := m.Credential != nil && m.Credential.Kind == ManagedCredential && r.managed.available()
	var selection credentialSelection
	var open sourceOpener
	if src.Audience.Origin == "" {
		m.Credential = nil
	} else if !keepManaged {
		policy := src.references()
		if policy.kind == ManagedCredential {
			return mountCandidate{}, GrantUnavailable()
		}
		if policy.kind == "env" && !policy.optional && !r.managed.available() {
			peers := saved.CredentialRecords(prior)
			selection, err = askStaticCredential(ask, password, saved, m.At, m.Credential, func(ref *CredentialRef) error {
				m.Credential = ref
				open, err = admitMount(app, m, src, saved, peers)
				return err
			})
			m.Credential = selection.ref
		} else {
			m.Credential, err = AskCredentialReference(ask, policy.prompt, m.Credential, func(raw string) (*CredentialRef, error) {
				if policy.optional && (raw == "" || raw == "-") {
					return nil, nil
				}
				return PromptReference(raw)
			}, func(ref *CredentialRef) error {
				_, err := policy.opener(ref)
				return err
			})
		}
		if err != nil {
			return mountCandidate{}, err
		}
	}
	candidate := mountCandidate{record: m, source: src, fresh: fresh, file: selection.file, open: open, deferredCredential: selection.deferred}
	if r.review != "" || selection.ref != nil {
		return candidate, nil
	}
	return candidate, src.Location.Confirm(ask, out, choice.label, m.At, "", "")
}

func (app *App) promptSource(ask Prompt, out io.Writer) (string, error) {
	names := app.sourceNames(SourceConnection.guided)
	switch len(names) {
	case 0:
		return "", &Problem{Code: "interaction_required", Message: "No interactive sources are available.", NextAction: "See mweave mount add --help for the available sources."}
	case 1:
		return names[0], nil
	}
	var current string
	if slices.Contains(names, "local") {
		current = "local"
	}
	var displayed []string
	var hint string
	for {
		label := "Source (? to list)"
		if len(displayed) != 0 {
			label = "Source (number or name, ? to list)"
		}
		query, err := ask(hint+label, current)
		hint = ""
		if err != nil {
			return "", err
		}
		query = strings.ToLower(strings.TrimSpace(query))
		if n, err := strconv.Atoi(query); err == nil && len(displayed) != 0 {
			if n > 0 && n <= len(displayed) {
				return displayed[n-1], nil
			}
			hint = "Choose a number from the displayed list.\n"
			continue
		}
		if slices.Contains(names, query) {
			return query, nil
		}
		if source, known := app.sources[query]; known && slices.ContainsFunc(source.connections, SourceConnection.available) {
			return "", sourceNeedsRecord()
		}
		matches := names
		if query != "?" {
			matches = nil
			for _, name := range names {
				if strings.Contains(name, query) || strings.Contains(strings.ToLower(app.sources[name].label), query) {
					matches = append(matches, name)
				}
			}
			switch len(matches) {
			case 1:
				return matches[0], nil
			case 0:
				hint = "No matching source. Enter ? to list available sources.\n"
				continue
			}
		}
		if err := app.printSources(out, matches, true); err != nil {
			return "", err
		}
		displayed = matches
	}
}

func sourceNeedsRecord() error {
	return &Problem{Code: "interaction_required", Message: "This source uses a configuration record.", NextAction: "Provide a record with --from FILE or --from -."}
}
