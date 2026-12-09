package cliapp

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
)

type inspectedGrant struct {
	data []byte
	err  error

	route   *Route
	options json.RawMessage
	problem error
}

// Only records referenced by this command are inspected. The cache releases
// their contents before listing or asking the user for input.
type mountInspection struct {
	grants map[string]inspectedGrant
	static map[CredentialRef]error
}

func (inspected *mountInspection) clear() {
	for _, grant := range inspected.grants {
		clear(grant.data)
	}
}

func (inspected *mountInspection) credential(m MountRecord, route *Route, base string) error {
	ref := m.Credential
	if ref == nil {
		if route.InspectWebsite != nil {
			return missingManagedGrant
		}
		return nil
	}
	switch ref.Kind {
	case "env", "file":
		if inspected.static == nil {
			return inspectExternalCredential(*ref, base)
		}
		key := *ref
		if ref.Kind == "file" {
			key.Ref = HostPath(base, ref.Ref)
		}
		err, ok := inspected.static[key]
		if !ok {
			err = inspectExternalCredential(key, "")
			inspected.static[key] = err
		}
		return err
	case ManagedCredential:
		if inspected.grants == nil {
			inspected.grants = make(map[string]inspectedGrant)
		}
		grant, ok := inspected.grants[ref.Ref]
		if !ok {
			grant.data, grant.err = InspectGrant(ref.Ref)
			inspected.grants[ref.Ref] = grant
		}
		if grant.err != nil {
			return grant.err
		}
		if grant.route == route && (route.InspectWebsite == nil || bytes.Equal(grant.options, m.Options)) {
			return grant.problem
		}
		grant.route, grant.options = route, m.Options
		grant.problem = checkManagedCredential(m, route, grant.data)
		inspected.grants[ref.Ref] = grant
		return grant.problem
	}
	return nil
}

func checkManagedCredential(m MountRecord, route *Route, data []byte) error {
	id := m.Credential.Ref
	if route.InspectWebsite != nil {
		return route.InspectWebsite(id, m.Options, func() ([]byte, error) { return bytes.Clone(data), nil })
	}
	if route.managed.available() {
		if route.managed.Kind == RotatingGrant {
			return route.managed.inspectRotation(id, data)
		}
		var record struct {
			ID        string        `json:"id"`
			Provider  string        `json:"provider"`
			SecretRef CredentialRef `json:"secret_ref"`
		}
		if json.Unmarshal(data, &record) != nil || record.ID != id ||
			record.Provider != route.managed.Provider {
			return GrantUnavailable()
		}
		if route.managed.Kind == ApplicationGrant {
			if !record.SecretRef.Valid() || record.SecretRef.Kind != "env" && record.SecretRef.Kind != "file" {
				return GrantUnavailable()
			}
			return inspectExternalCredential(record.SecretRef, "")
		}
	}
	return nil
}

func (p *ManagedAuthorization) inspectRotation(id string, data []byte) (err error) {
	g, err := p.DecodeGrant(data, id)
	if err != nil || !g.Pending {
		return err
	}
	lease, lockErr := AcquireGrant(id, false)
	if lockErr != nil {
		var problem *Problem
		if !errors.As(lockErr, &problem) || problem.Code != "credential_in_use" {
			return lockErr
		}
	} else {
		defer func() { err = errors.Join(err, lease.Lock.Close()) }()
	}
	// Re-read after sampling the lease. A completed replacement may have
	// become visible since the initial pending record.
	g, err = p.LoadGrant(id)
	if err != nil || !g.Pending {
		return err
	}
	if lockErr != nil {
		return lockErr
	}
	return RotationRecoveryProblem()
}

func inspectExternalCredential(ref CredentialRef, base string) error {
	value, err := readStaticCredential(&ref, base)
	if err != nil {
		return credentialReadProblem(&ref, base, err)
	}
	clear(value)
	return nil
}

func inspectMount(m MountRecord, route *Route, base string) error {
	var inspected mountInspection
	defer inspected.clear()
	return inspected.credential(m, route, base)
}

func (app *App) mountSummaries(saved ConfigSnapshot) []mountSummary {
	items := make([]mountSummary, 0, len(saved.Value.Mounts))
	inspected := mountInspection{static: make(map[CredentialRef]error)}
	defer inspected.clear()
	base := filepath.Dir(saved.Path)
	for _, m := range saved.Value.Mounts {
		route, err := app.mountRoute(m)
		item := mountSummary{At: m.At, Driver: m.Driver, DriverAvailable: err == nil, Connection: m.Connection}
		if err == nil {
			resolved, err := saved.ResolveMount(m)
			if err == nil {
				err = inspected.credential(resolved, route, base)
			}
			if err != nil {
				problem := *AppProblem(app, route.ProjectError(err))
				app.addMountRecovery(&problem, saved.entry, m)
				item.Problem = &problem
			}
		} else if problem := AppProblem(app, err); problem.Code == "invalid_config" {
			item.Problem = problem
		}
		items = append(items, item)
	}
	return items
}

func (m mountSummary) label() string {
	source, method := (MountRecord{Driver: m.Driver, Connection: m.Connection}).SavedSource()
	label := displayText(m.At) + "  ·  " + displayText(source)
	if method != "" {
		label += " (" + displayText(method) + ")"
	}
	if m.Problem != nil {
		label += "  ·  " + m.Problem.Message
	} else if !m.DriverAvailable {
		label += "  ·  unavailable in this build"
	}
	return label
}

func (app *App) chooseMount(saved ConfigSnapshot, ask Prompt) (string, error) {
	items := slices.DeleteFunc(app.mountSummaries(saved), func(m mountSummary) bool { return !m.DriverAvailable })
	if len(items) == 0 {
		return "", usage("No saved mounts are editable in this build.")
	}
	if len(items) == 1 {
		return items[0].At, nil
	}
	slices.SortStableFunc(items, func(a, b mountSummary) int {
		switch {
		case a.Problem != nil && b.Problem == nil:
			return -1
		case a.Problem == nil && b.Problem != nil:
			return 1
		default:
			return 0
		}
	})
	choices, labels := make([]string, len(items)), make([]string, len(items))
	for i, item := range items {
		choices[i], labels[i] = strconv.Itoa(i+1), item.label()
	}
	chosen, err := askMenu(ask, "Mount to edit", "", choices, labels)
	if err != nil {
		return "", err
	}
	return items[slices.Index(choices, chosen)].At, nil
}
