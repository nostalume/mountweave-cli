package cliapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"sync"

	core "github.com/nostalume/mountweave"
)

const PoolSourceID = "pool"

// PoolBuilder transfers already-open members only on success.
// Bindings follow opts.Members order. An offline member has a nil Driver.
type PoolBuilder func(ctx context.Context, opts PoolOptions, initialize bool, members []PoolBinding) (core.Driver, error)

type PoolBinding struct {
	Driver    core.Driver
	Namespace core.Namespace
}

func PoolRoute(build PoolBuilder, publication core.PublicationCapabilities) Route {
	r := SourceRoute(nil, func(opts PoolOptions, base string) (MountSource, error) {
		opts.MetadataPath = HostPath(base, opts.MetadataPath)
		return MountSource{pool: &opts, ProbeOnChange: true, Verify: VerifyNativeRoot(core.NativeKeys("", "")), Publication: publication}, nil
	})
	r.Interactive, r.DefaultNamespace, r.pool = false, core.KeyNamespace, build
	return r
}

type preparedPoolMember struct {
	open  sourceOpener
	route *Route
}

func (app *App) preparePool(opts PoolOptions, saved ConfigSnapshot, at string, peers iter.Seq[MountRecord]) ([]preparedPoolMember, error) {
	base := filepath.Dir(saved.Path)
	prepared := make([]preparedPoolMember, len(opts.Members))
	for i, member := range opts.Members {
		record := member.Record(at)
		s, err := PrepareMountSource(app, record, base)
		if err == nil {
			prepared[i].open, err = admitMount(app, record, s, saved, peers)
		}
		if err != nil {
			return nil, app.memberProblem(member.ID, err)
		}
		prepared[i].route = s.Route
	}
	return prepared, nil
}

func (app *App) openPool(ctx context.Context, src MountSource, saved ConfigSnapshot, m MountRecord, peers iter.Seq[MountRecord], initialize bool) (_ core.Driver, err error) {
	opts := *src.pool
	prepared, err := app.preparePool(opts, saved, m.At, peers)
	if err != nil {
		return nil, err
	}
	base := filepath.Dir(saved.Path)
	bindings := make([]PoolBinding, len(opts.Members))
	defer func() {
		for _, binding := range slices.Backward(bindings) {
			if binding.Driver != nil {
				err = errors.Join(err, binding.Driver.Close())
			}
		}
	}()
	writable := make(map[string]bool)
	var unavailable []*Problem
	for i, member := range opts.Members {
		source := prepared[i]
		bindings[i].Namespace = source.route.DefaultNamespace
		if member.Offline {
			continue
		}
		d, err := openDriver(ctx, source.open, member.Credential, base)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			p := app.memberProblem(member.ID, source.route.ProjectError(err))
			if !initialize && poolMemberUnavailable(source.route, err) {
				unavailable = append(unavailable, p)
				continue
			}
			return nil, p
		}
		bindings[i].Driver = d
		if _, ok := d.(core.FileCreator); initialize && ok {
			writable[member.FailureDomain] = true
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if initialize && len(writable) < opts.DataShards+opts.ParityShards {
		return nil, InvalidConfig("A new Pool requires enough writable members across independent failure domains.")
	}
	d, err := src.Route.pool(ctx, opts, initialize, bindings)
	if err == nil {
		if d == nil {
			return nil, InvalidConfig("The Pool constructor did not return a Driver.")
		}
		bindings = nil // The Pool owns the members after construction.
		if ctx.Err() != nil {
			return nil, errors.Join(ctx.Err(), d.Close())
		}
		for _, p := range unavailable {
			message := fmt.Sprintf("Mount %q. %s", m.At, p.Message)
			if p.NextAction != "" {
				message += "\n" + p.NextAction
			}
			ReportMountDiagnostic(ctx, message)
		}
	}
	return d, err
}

// A failed close or another accompanying failure must remain visible.
func poolMemberUnavailable(route *Route, err error) bool {
	for cause := err; cause != nil; {
		if joined, ok := cause.(interface{ Unwrap() []error }); ok {
			children := joined.Unwrap()
			if len(children) != 1 {
				return false
			}
			cause = children[0]
		} else {
			cause = errors.Unwrap(cause)
		}
	}
	if recovery := route.recoveryProblem(err); recovery != nil {
		return recovery.Reconnect
	}
	var problem *Problem
	if errors.As(err, &problem) {
		return problem.Reconnect || problem.Code == "credential_unavailable"
	}
	switch core.CodeOf(err) {
	case core.Unauthenticated, core.UpstreamTimeout, core.UpstreamThrottled:
		return true
	default:
		return false
	}
}

func (app *App) memberProblem(id string, err error) *Problem {
	p := *AppProblem(app, err)
	p.Message = fmt.Sprintf("Pool member %q. %s", id, p.Message)
	return &p
}

type PoolOptions struct {
	MetadataPath     string       `json:"metadata_path"`
	CatalogID        string       `json:"catalog_id"`
	CatalogMembers   []string     `json:"catalog_members"`
	DataShards       int          `json:"data_shards"`
	ParityShards     int          `json:"parity_shards"`
	ShardBytes       int          `json:"shard_bytes"`
	MaxBufferedBytes int64        `json:"max_buffered_bytes"`
	Concurrency      int          `json:"concurrency,omitempty"`
	Members          []PoolMember `json:"members"`
}

type PoolMember struct {
	ID              string          `json:"id"`
	Identity        string          `json:"identity"`
	FailureDomain   string          `json:"failure_domain"`
	MaxBytes        int64           `json:"max_bytes,omitempty"`
	ReclaimOnDelete bool            `json:"reclaim_on_delete,omitempty"`
	Offline         bool            `json:"offline,omitempty"`
	Driver          string          `json:"driver"`
	Connection      string          `json:"connection,omitempty"`
	Options         json.RawMessage `json:"options"`
	Credential      *CredentialRef  `json:"credential,omitempty"`
}

func (m PoolMember) Record(at string) MountRecord {
	return MountRecord{At: at, Driver: m.Driver, Connection: m.Connection, Options: m.Options, Credential: m.Credential}
}

func validatePool(m MountRecord) error {
	if m.Connection != "" {
		return InvalidConfig("Pool connection methods belong to its member records.")
	}
	var opts PoolOptions
	if err := DecodeObject(m.Options, &opts); err != nil {
		return err
	}
	if opts.MetadataPath == "" {
		return InvalidConfig("Pool requires options.metadata_path.")
	}
	if !core.ValidName(opts.CatalogID) || len(opts.CatalogMembers) != 2 || opts.CatalogMembers[0] == opts.CatalogMembers[1] {
		return InvalidConfig("Pool requires a catalog_id and two distinct member IDs in catalog_members.")
	}
	for _, member := range opts.Members {
		if !core.ValidName(member.ID) || member.Driver == PoolSourceID {
			return InvalidConfig("Pool needs named private members with non-Pool Drivers.")
		}
		if member.Credential.managed() {
			return InvalidConfig("Pool members use env, file or profile credential references.")
		}
		if err := validateRecord(member.Record(m.At)); err != nil {
			return err
		}
	}
	return nil
}

// CredentialRecords resolves peers once per invocation when admission needs them.
func (saved ConfigSnapshot) CredentialRecords(prior ...MountRecord) iter.Seq[MountRecord] {
	return saved.resolveCredentials(saved.credentialDeclarations(prior...))
}

type credentialDeclarations func() []MountRecord

func (declarations credentialDeclarations) all(yield func(MountRecord) bool) {
	slices.Values(declarations())(yield)
}

func (saved ConfigSnapshot) credentialDeclarations(prior ...MountRecord) credentialDeclarations {
	return sync.OnceValue(func() []MountRecord {
		var records []MountRecord
		for _, mounts := range [][]MountRecord{saved.Value.Mounts, prior} {
			for _, mount := range mounts {
				sources, _ := mount.sources()
				for source := range sources {
					if source.record.Credential != nil {
						records = append(records, source.record)
					}
				}
			}
		}
		return records
	})
}

// resolveCredentials takes ownership of the declaration list after preflight.
func (saved ConfigSnapshot) resolveCredentials(declarations credentialDeclarations) iter.Seq[MountRecord] {
	resolved := credentialDeclarations(sync.OnceValue(func() []MountRecord {
		records := declarations()
		for i := range records {
			records[i], _ = saved.ResolveMount(records[i])
		}
		return records
	}))
	return resolved.all
}

type configuredSource struct {
	record  MountRecord
	member  string
	offline bool
}

// The containing mount has already passed config validation.
func (m MountRecord) sources() (iter.Seq[configuredSource], string) {
	if m.Driver != PoolSourceID {
		return func(yield func(configuredSource) bool) {
			yield(configuredSource{record: m})
		}, ""
	}
	var opts PoolOptions
	_ = json.Unmarshal(m.Options, &opts)
	return func(yield func(configuredSource) bool) {
		for _, member := range opts.Members {
			if !yield(configuredSource{record: member.Record(m.At), member: member.ID, offline: member.Offline}) {
				return
			}
		}
	}, opts.MetadataPath
}
