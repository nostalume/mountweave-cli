package stock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave-cli/internal/filelock"
	"github.com/nostalume/mountweave-cli/internal/website"
	"github.com/nostalume/mountweave/drivers/alipan"
)

type aliPanStageBinding struct {
	Account string `json:"account"`
	Drive   string `json:"drive"`
	Folder  string `json:"folder"`
}

func aliPanStageKey(opts aliPanWebsiteOptions) string {
	sum := sha256.Sum256([]byte("alipan staging\x00" + opts.Account + "\x00" + opts.Drive))
	return hex.EncodeToString(sum[:16])
}

func aliPanStagePath(dir, key string) string {
	return filepath.Join(dir, key+".alipan-stage")
}

func aliPanRecovery(ctx context.Context, opts aliPanWebsiteOptions) (*alipan.WebsiteRecoveryOptions, error) {
	base, err := cliapp.GrantDirectory(false)
	if err != nil {
		return nil, err
	}
	stage := sha256.Sum256([]byte(opts.Write.StagingRootID))
	dir := filepath.Join(base, aliPanStageKey(opts)+"-"+hex.EncodeToString(stage[:16])+".alipan-recovery")
	if err := website.PrivateDirectory(dir, true); err != nil {
		return nil, cliapp.InvalidConfig("The local Aliyun Drive staging recovery directory is unavailable.")
	}
	return &alipan.WebsiteRecoveryOptions{
		Directory: dir,
		Lock: func(ctx context.Context, name string, wait bool) (func() error, error) {
			// Fixed stripes keep lock files bounded. Collisions delay a write
			// locally or cause a scan to skip that stripe.
			hash := sha256.Sum256([]byte(name))
			file, err := os.OpenFile(filepath.Join(dir, "lock-"+hex.EncodeToString(hash[:1])), os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				return nil, err
			}
			if !wait {
				ctx = nil
			}
			if ok, err := filelock.Acquire(ctx, file); !ok {
				return nil, errors.Join(err, file.Close())
			}
			return file.Close, nil
		},
		Report: func(pending int, err error) {
			if pending != 0 {
				cliapp.ReportMountDiagnostic(ctx, fmt.Sprintf("staging_recovery_pending: Aliyun Drive retained %d unresolved staging record(s).", pending))
			}
			if err != nil {
				cliapp.ReportMountDiagnostic(ctx, "staging_recovery_incomplete: Aliyun Drive could not finish checking staging records.")
			}
		},
	}, nil
}

// readAliPanStageBinding reads the shared protected record. It is not a login
// grant, so authorization enumeration never sees this file.
func readAliPanStageBinding(path string, opts aliPanWebsiteOptions) (string, error) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	raw, err := cliapp.ReadGrant(path)
	if err != nil {
		return "", err
	}
	var binding aliPanStageBinding
	if json.Unmarshal(raw, &binding) != nil || binding.Account != opts.Account ||
		binding.Drive != opts.Drive || binding.Folder == "" || binding.Folder == "root" {
		return "", cliapp.InvalidConfig("The saved Aliyun Drive staging binding is invalid.")
	}
	return binding.Folder, nil
}

func aliPanConfiguredStages(opts aliPanWebsiteOptions, records iter.Seq[cliapp.MountRecord]) []string {
	var ids []string
	add := func(write *alipan.WebsiteWriteOptions) {
		if write != nil && write.StagingRootID != "" && !slices.Contains(ids, write.StagingRootID) {
			ids = append(ids, write.StagingRootID)
		}
	}
	add(opts.Write)
	if records == nil {
		return ids
	}
	for m := range records {
		driver, connection := m.SavedSource()
		if driver != "alipan" || connection != "website" {
			continue
		}
		var peer aliPanWebsiteOptions
		if cliapp.DecodeObject(m.Options, &peer) == nil && peer.Account == opts.Account && peer.Drive == opts.Drive {
			add(peer.Write)
		}
	}
	return ids
}

func aliPanProtectedStaging(opts aliPanWebsiteOptions, records iter.Seq[cliapp.MountRecord]) ([]string, error) {
	dir, err := cliapp.GrantDirectoryPath()
	if err != nil {
		return nil, err
	}
	root, err := readAliPanStageBinding(aliPanStagePath(dir, aliPanStageKey(opts)), opts)
	if err != nil {
		return nil, err
	}
	ids := aliPanConfiguredStages(opts, records)
	if root != "" && !slices.Contains(ids, root) {
		ids = append(ids, root)
	}
	return ids, nil
}

// configureAliPanStaging runs only after confirmation. The account/drive lease
// serializes folder provisioning even when two mounts use different grants.
func configureAliPanStaging(ctx context.Context, account alipan.WebsiteAccount, opts aliPanWebsiteOptions, saved cliapp.ConfigSnapshot, writable bool) (_ aliPanWebsiteOptions, err error) {
	if !writable && opts.Write == nil {
		return opts, nil
	}
	if err := account.CheckBinding(opts.Account, opts.Drive); err != nil {
		return opts, err
	}
	key := aliPanStageKey(opts)
	lease, err := cliapp.AcquireGrant(key, true)
	if err != nil {
		return opts, err
	}
	defer func() { err = errors.Join(err, lease.Lock.Close()) }()
	lease.Path = aliPanStagePath(filepath.Dir(lease.Path), key)
	stored, err := readAliPanStageBinding(lease.Path, opts)
	if err != nil {
		return opts, err
	}
	root := stored
	if root == "" {
		if ids := aliPanConfiguredStages(opts, saved.CredentialRecords()); len(ids) != 0 {
			root = ids[0]
		}
	}
	root, err = account.PrepareStaging(ctx, root)
	if err != nil {
		return opts, err
	}
	if stored == "" {
		data, err := json.Marshal(aliPanStageBinding{Account: opts.Account, Drive: opts.Drive, Folder: root})
		if err != nil {
			return opts, err
		}
		// Once the provider confirms a folder, remember it even if the local
		// mount edit was canceled in the meantime.
		persist, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		if _, err := lease.Save(persist, data, false); err != nil {
			return opts, err
		}
	}
	if !writable {
		opts.Write = nil
		return opts, nil
	}
	write := alipan.WebsiteWriteOptions{PartSize: aliPanPartSize, MaxBufferedBytes: aliPanPartSize}
	if opts.Write != nil {
		write = *opts.Write
	}
	write.StagingRootID = root
	opts.Write = &write
	return opts, nil
}
