package cliapp

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	core "github.com/nostalume/mountweave"
)

type mountSummary struct {
	At              string   `json:"at"`
	Driver          string   `json:"driver"`
	DriverAvailable bool     `json:"driver_available"`
	Connection      string   `json:"connection,omitempty"`
	Problem         *Problem `json:"problem,omitempty"`
}

type MountReceipt struct {
	At     string `json:"at"`
	Effect string `json:"effect"`
}

func (app *App) runMount(ctx context.Context, saved ConfigSnapshot, a arguments, in io.Reader, diagnostics io.Writer) (any, string, error) {
	if a.command.name != "list" {
		return app.changeMount(ctx, saved, a, in, diagnostics)
	}
	items := app.mountSummaries(saved)
	var lines strings.Builder
	if !a.json {
		for _, item := range items {
			fmt.Fprintln(&lines, item.label())
			if item.Problem != nil && item.Problem.NextAction != "" {
				for _, line := range strings.Split(item.Problem.NextAction, "\n") {
					fmt.Fprintln(&lines, "  "+line)
				}
			}
		}
	}
	return struct {
		Items []mountSummary `json:"items"`
	}{items}, lines.String(), nil
}

func (app *App) changeMount(ctx context.Context, saved ConfigSnapshot, a arguments, in io.Reader, diagnostics io.Writer) (any, string, error) {
	base := filepath.Dir(saved.Path)
	var at string
	if len(a.operands) != 0 {
		at = mountedPath(a.operands[0], true)
		if err := core.ValidatePath(at); err != nil {
			return nil, "", err
		}
	}
	var ask Prompt
	var password secretPrompt
	if a.from == "" && a.command.name != "remove" {
		defer closeOnCancel(ctx, in)()
		ask, password = setupPrompts(ctx, in, diagnostics)
	}
	if a.command.name == "edit" && at == "" && ask != nil {
		var err error
		at, err = app.chooseMount(saved, ask)
		if err != nil {
			return nil, "", err
		}
	}
	var prior MountRecord
	if a.command.name != "add" {
		i := slices.IndexFunc(saved.Value.Mounts, func(m MountRecord) bool { return m.At == at })
		if i < 0 {
			return nil, "", core.Fail(core.NotFound, nil)
		}
		prior = saved.Value.Mounts[i]
		if a.command.name == "remove" {
			saved.Value.Mounts = slices.Delete(saved.Value.Mounts, i, i+1)
			applied, err := saved.Save(ctx)
			return mountSaveResult(prior.At, "Removed mount %q from configuration.\n", applied, err)
		}
	}
	if a.dryRun {
		return app.previewMount(ctx, saved, prior, a.from, in)
	}
	priorRoute, priorErr := app.mountRoute(prior)
	var authorization ManagedAuthorization
	var localError error
	var websiteSettings bool
	prior, localError = saved.ResolveMount(prior)
	if ask != nil && prior.Driver != "" {
		if priorErr != nil {
			return nil, "", priorErr
		}
		if a.reconnect && (priorRoute.Setup == nil || priorRoute.InspectWebsite == nil) {
			return nil, "", usage("--reconnect applies to a website mount. Use mount edit for its other settings.")
		}
		if localError == nil && (prior.Credential.managed() || priorRoute.InspectWebsite != nil) {
			localError = inspectMount(prior, priorRoute, base)
		}
		if localError != nil {
			if _, err := fmt.Fprintln(diagnostics, AppProblem(app, localError).Message); err != nil {
				return nil, "", err
			}
		}
		if priorRoute.Setup != nil {
			if priorRoute.InspectWebsite != nil {
				current := "settings"
				if p := AppProblem(app, localError); a.reconnect || p != nil && p.Reconnect {
					current = "reconnect"
				}
				choice, err := askMenu(ask, "Edit mount", current, []string{"settings", "reconnect"}, []string{"Edit settings", "Reconnect"})
				if err != nil {
					return nil, "", err
				}
				websiteSettings = choice == "settings"
			}
			if !websiteSettings {
				receipt, line, err := priorRoute.Setup(ctx, saved, prior, prior, ask, diagnostics)
				return receipt, line, priorRoute.ProjectError(err)
			}
		}
		authorization = priorRoute.managed
	}
	var candidate mountCandidate
	defer func() { candidate.file.clear() }()
	var err error
	action := "settings"
	var accountLabel string
	if ask != nil && authorization.available() && prior.Credential.managed() {
		choices := []string{"settings", "switch"}
		labels := []string{"Edit settings", "Switch authorization"}
		prompt := "Edit mount"
		if MayReconnectGrant(localError) {
			action, choices = "reconnect", []string{"reconnect", "settings"}
			labels = []string{"Reconnect", "Edit settings"}
			prompt = fmt.Sprintf("Reconnect %q to %s using its saved folder", prior.At, authorization.Label)
		} else if authorization.Kind != StaticGrant {
			choices = append(choices, "reauthorize")
			labels = append(labels, "Renew authorization")
		}
		action, err = askMenu(ask, prompt, action, choices, labels)
		if err != nil {
			return nil, "", err
		}
	}
	reconnecting := action == "reconnect"
	peers := saved.CredentialRecords()
	switch {
	case ask == nil:
		candidate, err = app.readMountRecord(ctx, a.from, prior, priorRoute, base, in)
	case action == "settings":
		candidate, err = app.promptMount(ctx, at, prior, priorRoute, saved, ask, password, diagnostics)
		if route := candidate.source.Route; err == nil && route.Setup != nil {
			if !websiteSettings {
				receipt, line, err := route.Setup(ctx, saved, prior, candidate.record, ask, diagnostics)
				return receipt, line, route.ProjectError(err)
			}
			if route.EditSettings != nil {
				receipt, line, err := route.EditSettings(ctx, saved, prior, candidate.record, ask, diagnostics)
				return receipt, line, route.ProjectError(err)
			}
			candidate.source, err = PrepareMountSource(app, candidate.record, base)
		}
	default:
		src, err := priorRoute.prepareMount(&prior.Options, base, nil)
		if err == nil && !reconnecting {
			_, err = admitMount(app, prior, src, saved, peers)
		}
		if err != nil {
			return nil, "", err
		}
		var old OAuthGrant
		if !reconnecting {
			old, err = authorization.LoadGrant(prior.Credential.Ref)
			if err != nil {
				return nil, "", err
			}
			if action == "reauthorize" {
				return authorization.reauthorize(ctx, app, saved, prior, priorRoute, old, ask, diagnostics)
			}
		}
		scopes, err := authorization.requiredScopes(prior.Options)
		if err != nil {
			return nil, "", err
		}
		selected, err := authorization.selectGrant(ctx, base, ask, diagnostics, scopes, old, false, reconnecting)
		if err != nil {
			return nil, "", err
		}
		m := prior
		m.Credential, accountLabel = selected.ref, selected.label
		candidate = mountCandidate{record: m, source: src, fresh: selected.fresh}
	}
	if cancelErr := ctx.Err(); cancelErr != nil {
		return nil, "", cancelErr
	}
	if err == nil && ask != nil {
		err = validateRecord(candidate.record)
	}
	if err != nil {
		return nil, "", err
	}
	m, src, grant := candidate.record, candidate.source, candidate.fresh
	unchanged := MountReceipt{m.At, core.Unchanged.String()}
	m, err = saved.ResolveMount(m)
	if err != nil && !MayReconnectGrant(err) {
		return unchanged, "", err
	}
	pending := m.Credential.managed() && m.Credential.Ref == "" || candidate.deferredCredential
	open := candidate.open
	static := open != nil
	if !static {
		open, err = admitMount(app, m, src, saved, peers)
		if err != nil {
			return unchanged, "", err
		}
	}
	credentialChanged := (m.Credential != nil || prior.Credential != nil) &&
		!sameReference(m.Credential, prior.Credential, base, nil)
	optionsChanged := !bytes.Equal(m.Options, prior.Options)
	probe := reconnecting || grant != nil || candidate.file != nil || prior.At == "" || credentialChanged ||
		m.Driver != prior.Driver || src.Route != priorRoute || src.ProbeOnChange && optionsChanged
	reviewLocation := ask != nil && (src.Route.review != "" || static)
	if !probe && optionsChanged && (src.KeyFile != "" && !candidate.sameKeyFile || reviewLocation) {
		old, err := priorRoute.prepareMount(&prior.Options, base, nil)
		probe = err != nil || src.KeyFile != "" && old.KeyFile != src.KeyFile || reviewLocation && old.Location != src.Location
	}
	id, _ := m.SavedSource()
	label := cmp.Or(src.Route.review, app.sources[id].label, m.Driver)
	writeReview := func(verification string) error {
		if err := src.Location.Review(diagnostics, label, m.At, accountLabel, verification); err != nil {
			return err
		}
		if !static {
			return nil
		}
		ref := m.Credential
		location := ref.Ref
		if ref.Kind == "file" {
			location = HostPath(base, location)
			if candidate.file != nil {
				location = candidate.file.target
			}
		}
		_, err := fmt.Fprintf(diagnostics, "  Credential      %s %q\n", ref.Kind, location)
		return err
	}
	return commitMount(ctx, saved, prior, m, func(next ConfigSnapshot) (string, error) {
		if pending {
			if reviewLocation {
				if candidate.deferredCredential {
					if err := writeReview("Credential setup pending"); err != nil {
						return "", err
					}
				}
				if err := Confirm(ask, "Save mount for later connection?"); err != nil {
					return "", err
				}
			}
			if candidate.deferredCredential {
				action := credentialReadProblem(m.Credential, base, os.ErrNotExist).NextAction
				return "Saved mount %q. " + strings.ReplaceAll(action, "%", "%%") + "\n", nil
			}
			return "Saved mount %q. Use mount edit to connect it on this machine.\n", nil
		}
		if probe {
			var err error
			if grant != nil {
				err = src.Route.managed.probeGrant(ctx, src, m, *grant)
			} else {
				d, openErr := app.openMountDriver(ctx, src, open, next, m, next.CredentialRecords(prior), prior.At == "", candidate.file)
				err = src.Route.ProjectError(src.verifyAndClose(ctx, d, openErr))
			}
			if err != nil {
				return "", err
			}
		}
		if reviewLocation || accountLabel != "" {
			verification := "Existing location retained"
			if probe {
				verification = "Selected location verified"
			}
			if err := writeReview(verification); err != nil {
				return "", err
			}
		}
		switch {
		case reconnecting:
			if err := ConfirmRestoredBinding(ask, diagnostics, m.At); err != nil {
				return "", err
			}
		case action == "switch":
			if err := Confirm(ask, "Use this authorization for the saved folder?"); err != nil {
				return "", err
			}
		case reviewLocation:
			if err := Confirm(ask, "Save mount?"); err != nil {
				return "", err
			}
		}
		if grant != nil {
			if err := grant.persistNew(ctx); err != nil {
				return "", err
			}
			if _, err := fmt.Fprintf(diagnostics, "Saved authorization for %q.\n", grant.Label); err != nil {
				return "", err
			}
		}
		if probe {
			return verifiedMountMessage, nil
		}
		return "Saved mount %q.\n", nil
	}, nil, candidate.file)
}

const verifiedMountMessage = "Saved mount %q after verifying the selected location.\n"

// CommitMount publishes a local binding and any explicit change to the mount declaration.
func CommitMount(ctx context.Context, saved ConfigSnapshot, prior, m MountRecord, verify func(ConfigSnapshot) (string, error), websiteGrant []byte) (receipt MountReceipt, message string, err error) {
	return commitMount(ctx, saved, prior, m, verify, websiteGrant, nil)
}

func commitMount(ctx context.Context, saved ConfigSnapshot, prior, m MountRecord, verify func(ConfigSnapshot) (string, error), websiteGrant []byte, change *credentialFileChange) (receipt MountReceipt, message string, err error) {
	unchanged := MountReceipt{m.At, core.Unchanged.String()}
	if err := ctx.Err(); err != nil {
		return unchanged, "", err
	}
	// Resolve export conflicts before the new destination can receive a probe.
	saved, err = stageMount(saved, prior, m)
	if err != nil {
		return unchanged, "", err
	}
	message = verifiedMountMessage
	if change != nil {
		target, err := saved.credentialTarget(change.path)
		if err != nil {
			return unchanged, "", err
		}
		if target != change.target {
			return unchanged, "", ConfigConflict()
		}
	}
	if verify != nil {
		if err := CheckStorageLocations(saved, true); err != nil {
			return unchanged, "", err
		}
		message, err = verify(saved)
		if err != nil {
			return unchanged, "", err
		}
	}
	if websiteGrant != nil {
		if !m.Credential.managed() {
			return unchanged, "", GrantUnavailable()
		}
		lease, grantErr := AcquireGrant(m.Credential.Ref, true)
		if grantErr != nil {
			return unchanged, "", grantErr
		}
		defer func() { err = errors.Join(err, lease.Lock.Close()) }()
		published, grantErr := lease.Save(ctx, websiteGrant, false)
		defer func() {
			if published && receipt.Effect != core.Applied.String() {
				err = errors.Join(err, os.Remove(lease.Path))
			}
		}()
		if grantErr != nil {
			return unchanged, "", grantErr
		}
	}
	if m.Credential.managed() && ValidGrantID(m.Credential.Ref) {
		key := bindingKey(m)
		save := func() (bool, error) { return saved.saveValidated(ctx) }
		if prior.Credential.managed() && bindingKey(prior) == key {
			save = nil
			message = "Connected %q on this machine.\n"
		}
		applied, saveErr := saved.saveBinding(ctx, key, m.Credential.Ref, save)
		if !applied && saveErr == nil && save == nil {
			return unchanged, fmt.Sprintf("Verified the saved connection for %q.\n", m.At), nil
		}
		return mountSaveResult(m.At, message, applied, saveErr)
	}
	credentialOnly := change != nil && prior.Credential != nil && *prior.Credential == *m.Credential && bindingKey(prior) == bindingKey(m)
	if credentialOnly {
		message = "Saved credential and verified mount %q.\n"
	}
	applied, saveErr := saved.saveWithCredential(ctx, change, credentialOnly)
	return mountSaveResult(m.At, message, applied, saveErr)
}

func mountSaveResult(at, message string, applied bool, err error) (MountReceipt, string, error) {
	if !applied {
		return MountReceipt{at, core.Unchanged.String()}, "", err
	}
	return MountReceipt{at, core.Applied.String()}, fmt.Sprintf(message, at), err
}

func MountPathConflicts(mounts []MountRecord, at, replacing string) bool {
	return slices.ContainsFunc(mounts, func(other MountRecord) bool {
		return other.At != replacing && (core.Within(at, other.At) || core.Within(other.At, at))
	})
}
