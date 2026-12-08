//go:build mweave_pool

package stock

import (
	"context"
	"errors"
	"os"
	"time"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave/drivers/pool"
	bolt "go.etcd.io/bbolt/errors"
)

func poolRoute() cliapp.Route {
	var driver pool.Driver
	return cliapp.PoolRoute(openPool, driver.PublicationCapabilities(core.KeyNamespace))
}

func openPool(ctx context.Context, opts cliapp.PoolOptions, initialize bool, bindings []cliapp.PoolBinding) (core.Driver, error) {
	native := pool.Options{
		MetadataPath: opts.MetadataPath, DataShards: opts.DataShards, ParityShards: opts.ParityShards,
		CatalogID: opts.CatalogID, CatalogMembers: [2]string(opts.CatalogMembers),
		ShardBytes: opts.ShardBytes, MaxBufferedBytes: opts.MaxBufferedBytes, Concurrency: opts.Concurrency,
		Members: make([]pool.Member, len(opts.Members)), LockTimeout: time.Second,
	}
	for i, member := range opts.Members {
		native.Members[i] = pool.Member{
			ID: member.ID, Identity: member.Identity, FailureDomain: member.FailureDomain,
			MaxBytes: member.MaxBytes, ReclaimOnDelete: member.ReclaimOnDelete,
			Driver: bindings[i].Driver, Namespace: bindings[i].Namespace,
		}
	}
	construct := pool.New
	if !initialize {
		construct = pool.OpenExisting
	}
	d, err := construct(ctx, native)
	if !initialize && errors.Is(err, os.ErrNotExist) {
		return nil, &cliapp.Problem{Code: "pool_metadata_missing", Message: "The Pool index and remote catalog could not be found.", NextAction: "Check the configured catalog identity and member roots, or restore a matching local index backup."}
	}
	if errors.Is(err, pool.ErrIncompatibleFormat) {
		return nil, &cliapp.Problem{Code: "pool_format_unsupported", Message: "The Pool database uses an older format.", NextAction: "Read the existing Pool with the earlier binary and copy its contents to a new Pool using separate member roots."}
	}
	if errors.Is(err, bolt.ErrTimeout) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &cliapp.Problem{Code: "pool_in_use", Message: "The Pool metadata database is in use.", NextAction: "Use the running export or stop its process before opening this Pool locally."}
	}
	return cliapp.NativeDriver(d, err)
}
