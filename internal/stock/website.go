package stock

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"

	"github.com/chromedp/chromedp"
	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave/drivers/alipan"
	"github.com/nostalume/mountweave/drivers/lanzou"
	"github.com/nostalume/mountweave/drivers/mobilepan"
	"github.com/nostalume/mountweave/drivers/pan123"
	pan123cdp "github.com/nostalume/mountweave/drivers/pan123/cdp"
	"github.com/nostalume/mountweave/drivers/quark"
	quarkcdp "github.com/nostalume/mountweave/drivers/quark/cdp"
	"github.com/nostalume/mountweave/drivers/uc"
)

func pan123WebsiteRoute() *cliapp.Route {
	const entry = pan123cdp.Origin + "/"
	source := websiteSource{
		ID: "pan123", Name: "123 Cloud Drive", Entry: entry, Access: "Browse, download, move and recycle files",
		SignIn: pan123.ErrWebsiteSignIn, BindingMismatch: pan123.ErrWebsiteBindingMismatch,
	}
	route := source.withPage(entry, func(page websitePage) websiteSession {
		session := pan123cdp.New(page.Tab)
		return websiteSession{
			Account: session.Account,
			Mount: func(ctx context.Context, account, root, rootID string, release func() error) (websiteDriver, error) {
				return pan123.OpenWebsite(ctx, pan123.WebsiteOptions{
					Session: session, Account: account, RootPath: root, RootID: rootID,
					ContentClient: storageHTTPClient, Release: release,
				})
			},
		}
	}).route()
	return &route
}

func mobilePanWebsiteRoute() cliapp.Route {
	source := websiteSource{
		ID: cliapp.MobilePanSource, Name: "China Mobile Cloud", Entry: mobilepan.WebsiteURL,
		Access: "Browse, download, upload, move and recycle files, and create directories",
		SignIn: mobilepan.ErrWebsiteSignIn, BindingMismatch: mobilepan.ErrWebsiteBindingMismatch,
	}
	return source.withPage(mobilepan.WebsiteURL, func(page websitePage) websiteSession {
		return websiteSession{
			Account: (mobilepan.Website{Call: page.Call}).AccountID,
			Mount: func(ctx context.Context, account, root, rootID string, release func() error) (websiteDriver, error) {
				directory, err := websiteUploadDirectory()
				if err != nil {
					return nil, err
				}
				session := mobilepan.Website{
					Call: page.Call, ExpectedRootID: rootID, Release: release,
					Upload: &mobilepan.WebsiteUploadOptions{StagingDirectory: directory, MaxStagingBytes: maxWebsiteStagingBytes},
				}
				return session.Open(ctx, account, root, storageHTTPClient)
			},
		}
	}).route()
}

func ucWebsiteRoute() cliapp.Route {
	source := websiteSource{
		ID: cliapp.UcSource, Name: "UC Cloud Drive", Entry: uc.WebsiteURL, Access: "Browse, download and recycle files",
		SignIn: uc.ErrWebsiteSignIn, BindingMismatch: uc.ErrWebsiteBindingMismatch,
	}
	return source.withPage(uc.WebsiteURL, func(page websitePage) websiteSession {
		return websiteSession{
			Account: func(ctx context.Context) (string, error) { return uc.WebsiteAccount(ctx, page.Call) },
			Mount: func(ctx context.Context, account, root, rootID string, release func() error) (websiteDriver, error) {
				return uc.OpenWebsite(ctx, uc.WebsiteOptions{
					Call: page.Call, Tab: page.Tab, Account: account, RootPath: root, RootID: rootID, Release: release,
				})
			},
		}
	}).route()
}

func quarkWebsiteRoute() cliapp.Route {
	source := websiteSource{
		ID: cliapp.QuarkSource, Name: "Quark Cloud Drive", Entry: quark.WebsiteLoginURL, Access: "Browse, download and recycle files",
		Publication: core.PublicationCapabilities{Known: true},
		SignIn:      quark.ErrWebsiteSignIn, BindingMismatch: quark.ErrWebsiteBindingMismatch,
	}
	return source.withPage(quark.WebsiteURL, func(page websitePage) websiteSession {
		return quarkWebsiteSession(page.Call, quarkcdp.Transfer(page.Tab))
	}).route()
}

func quarkWebsiteSession(call quark.WebsiteCall, transfer quark.WebsiteTransfer) websiteSession {
	return websiteSession{
		Account: func(ctx context.Context) (string, error) { return quark.WebsiteAccount(ctx, call) },
		Mount: func(ctx context.Context, account, root, rootID string, release func() error) (websiteDriver, error) {
			return quark.OpenWebsite(ctx, quark.WebsiteOptions{
				Call: call, Transfer: transfer, Account: account, RootPath: root, RootID: rootID, Release: release,
			})
		},
	}
}

var openLanZouWebsite = func(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string) (lanzou.WebsiteOptions, error) {
	page, err := openWebsitePage(ctx, binary, options, profile, lanzou.WebsiteURL, nil)
	return lanzou.WebsiteOptions{Call: page.Call, Tab: page.Tab, Release: page.Release}, err
}

type lanZouOptions struct {
	Root string `json:"root_id"`
}

type lanZouGrant struct {
	Provider string `json:"provider"`
	Account  string `json:"account,omitempty"`
	Root     string `json:"root_id"`
}

func lanZouWebsiteRoute() cliapp.Route {
	r := cliapp.SourceRoute(nil, prepareLanZouWebsite)
	r.SignIn, r.BindingMismatch = lanzou.ErrWebsiteSignIn, lanzou.ErrWebsiteBindingMismatch
	r.SignInProblem = &cliapp.Problem{Code: string(core.UpstreamAccessDenied), Message: "The LanZou sign-in has expired.", NextAction: "Sign in again.", Reconnect: true}
	return attachWebsiteSetup(r, websiteLogin{
		Name: "LanZou Cloud", Entry: lanzou.LoginURL, Access: "Browse, download and recycle files", ReplaceReference: true,
	}, restoreLanZou, verifyLanZou)
}

func prepareLanZouWebsite(opts lanZouOptions, _ string) (cliapp.MountSource, error) {
	if !lanzou.ValidRootID(opts.Root) {
		return cliapp.MountSource{}, cliapp.InvalidConfig("LanZou needs a verified folder ID. Use mweave mount add to select it.")
	}
	return cliapp.MountSource{
		ProbeOnChange: true,
		Audience:      cliapp.CredentialAudience{Origin: lanzou.WebsiteURL},
		OpenManaged: func(ctx context.Context, id string) (core.Driver, error) {
			return openLanZouMount(ctx, id, opts.Root)
		},
	}, nil
}

func loadLanZouGrant(read func() ([]byte, error), root string) (lanZouGrant, error) {
	return readWebsiteGrant(read, func(bound lanZouGrant) bool {
		return bound.Provider == cliapp.LanZouSource && bound.Root == root
	})
}

func restoreLanZou(opts lanZouOptions, read func() ([]byte, error)) (websiteBinding[lanZouGrant], error) {
	bound, err := loadLanZouGrant(read, opts.Root)
	if err == nil && bound.Provider == "" && !lanzou.ValidRootID(opts.Root) {
		err = cliapp.InvalidConfig("LanZou needs a verified folder ID. Use mweave mount add to select it.")
	}
	bound.Root = opts.Root
	folder := "Saved LanZou folder"
	if bound.Root == lanzou.RootFolderID {
		folder = "/"
	}
	return websiteBinding[lanZouGrant]{Native: bound, Folder: folder, Verified: bound.Account != ""}, err
}

func verifyLanZou(ctx context.Context, candidate *websiteCandidate, bound lanZouGrant) (websiteSelection, error) {
	if !candidate.Existing {
		bound.Root = lanzou.RootFolderID
	}
	d, err := openLanZouDriver(ctx, candidate.Browser, candidate.Options, candidate.Profile, bound, nil)
	if err != nil {
		return websiteSelection{}, err
	}
	candidate.Release = d.Close
	folder, root, err := chooseWebsiteFolder(candidate, "LanZou Cloud", "/", !candidate.Existing, func(path string) (string, error) {
		return d.FolderID(ctx, path)
	})
	if err != nil {
		return websiteSelection{}, err
	}
	return websiteSelection{Options: lanZouOptions{Root: root}, Grant: lanZouGrant{cliapp.LanZouSource, d.Account(), root}, Folder: folder}, nil
}

func aliPanWebsiteRoute() cliapp.Route {
	r := cliapp.SourceRoute(nil, prepareAliPanWebsite)
	r.SignIn, r.SignInProblem = alipan.ErrWebsiteSignIn, websiteSignInProblem("Aliyun Drive")
	r.BindingMismatch = alipan.ErrWebsiteBindingMismatch
	r.EditSettings = editAliPanWebsite
	return attachWebsiteSetup(r, websiteLogin{
		Name: "Aliyun Drive", Entry: alipan.WebsiteLoginURL, SeparateGrantID: true,
		Instructions: "Close the sign-in window when the plain text page appears.",
	}, restoreAliPan, verifyAliPan)
}

var openAliPanWebsite = func(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string) (alipan.Website, error) {
	page, err := openWebsitePage(ctx, binary, options, profile, alipan.WebsiteURL, alipan.WebsiteWritePaths())
	return alipan.Website{Call: page.Call, Release: page.Release}, err
}

func restoreAliPan(options aliPanWebsiteOptions, read func() ([]byte, error)) (websiteBinding[aliPanWebsiteOptions], error) {
	grant, err := readAliPanWebsite(read, options)
	binding := websiteBinding[aliPanWebsiteOptions]{Native: options, Profile: grant.Profile, Folder: "Saved resource drive folder", Verified: true}
	if options.RootID == "root" {
		binding.Folder = "/"
	}
	binding.Access = aliPanWebsiteAccess(options.Write != nil)
	return binding, err
}

func aliPanWebsiteAccess(writable bool) string {
	if writable {
		return "Browse, download, upload new files, move and recycle"
	}
	return websiteReadAccess
}

func askAliPanWebsiteAccess(ask cliapp.Prompt, writable bool) (bool, error) {
	current := "read"
	if writable {
		current = "read_write"
	}
	chosen, err := cliapp.AskMenu(ask, "Mount access", current, "read", "read_write")
	return chosen == "read_write", err
}

func editAliPanWebsite(ctx context.Context, saved cliapp.ConfigSnapshot, prior, record cliapp.MountRecord, ask cliapp.Prompt, out io.Writer) (receipt cliapp.MountReceipt, _ string, err error) {
	unchanged := cliapp.MountReceipt{At: record.At, Effect: core.Unchanged.String()}
	var opts aliPanWebsiteOptions
	if err := cliapp.DecodeObject(prior.Options, &opts); err != nil {
		return unchanged, "", err
	}
	if prior.Credential == nil || prior.Credential.Ref == "" {
		return unchanged, "", cliapp.GrantUnavailable()
	}
	writable, err := askAliPanWebsiteAccess(ask, opts.Write != nil)
	if err != nil {
		return unchanged, "", err
	}
	verified, err := loadAliPanWebsiteSession(ctx, prior.Credential.Ref, opts)
	if err != nil {
		return unchanged, "", err
	}
	defer func() { err = errors.Join(err, verified.release()) }()
	root := alipan.WebsiteRoot{Account: opts.Account, DriveID: opts.Drive, RootID: opts.RootID}
	if err := verified.account.CheckRoots(ctx, root, nil); err != nil {
		return unchanged, "", err
	}
	folder := "Saved resource drive folder"
	if opts.RootID == "root" {
		folder = "/"
	}
	location := cliapp.MountLocation{Location: folder, Access: aliPanWebsiteAccess(writable), Quote: true}
	if err := location.Confirm(ask, out, "Aliyun Drive", record.At, verified.account.Name, "Saved location verified"); err != nil {
		return unchanged, "", err
	}
	opts, err = prepareVerifiedAliPanWrite(ctx, verified.account, opts, saved, writable)
	if err != nil {
		return unchanged, "", err
	}
	record.Options, err = json.Marshal(opts)
	if err != nil {
		return unchanged, "", err
	}
	return cliapp.CommitMount(ctx, saved, prior, record, nil, nil)
}

func verifyAliPan(ctx context.Context, candidate *websiteCandidate, options aliPanWebsiteOptions) (websiteSelection, error) {
	site, err := openAliPanWebsite(ctx, candidate.Browser, candidate.Options, candidate.Profile)
	if err != nil {
		return websiteSelection{}, err
	}
	candidate.Release = site.Release
	account, err := site.Account(ctx)
	if errors.Is(err, alipan.ErrWebsiteSignIn) {
		return websiteSelection{}, &cliapp.Problem{Code: "interaction_required", Message: "The browser did not retain an Aliyun Drive sign-in.", NextAction: "Retry setup, finish signing in and close the window before continuing. Leave the site's remember sign-in option enabled if offered."}
	}
	if err != nil {
		return websiteSelection{}, err
	}
	var selected websiteSelection
	if candidate.Existing {
		var shared []alipan.WebsiteRoot
		if candidate.Shared != nil {
			for source := range candidate.Shared {
				var bound aliPanWebsiteOptions
				id, method := source.SavedSource()
				if id != "alipan" || method != "website" || cliapp.DecodeObject(source.Options, &bound) != nil {
					return websiteSelection{}, cliapp.AuthorizationScopeConflict()
				}
				shared = append(shared, alipan.WebsiteRoot{Account: bound.Account, DriveID: bound.Drive, RootID: bound.RootID})
			}
		}
		selected := alipan.WebsiteRoot{Account: options.Account, DriveID: options.Drive, RootID: options.RootID}
		if err := account.CheckRoots(ctx, selected, shared); err != nil {
			if core.CodeOf(err) == core.InvalidRequest && errors.Is(err, alipan.ErrWebsiteBindingMismatch) {
				return websiteSelection{}, cliapp.AuthorizationScopeConflict()
			}
			return websiteSelection{}, err
		}
	} else {
		protected, err := aliPanProtectedStaging(aliPanWebsiteOptions{Account: account.ID, Drive: account.ResourceDrive}, candidate.Saved.CredentialRecords())
		if err != nil {
			return websiteSelection{}, err
		}
		var root string
		selected.Folder, root, err = chooseWebsiteFolder(candidate, "the resource drive", "", true, func(path string) (string, error) {
			d, root, err := account.Open(ctx, "", path, nil, nil, protected...)
			if err == nil {
				candidate.Release = d.Close
			}
			return root, err
		})
		if err != nil {
			return websiteSelection{}, err
		}
		options = aliPanWebsiteOptions{Account: account.ID, Drive: account.ResourceDrive, RootID: root}
		writable, err := askAliPanWebsiteAccess(candidate.Prompt, false)
		if err != nil {
			return websiteSelection{}, err
		}
		selected.Access = aliPanWebsiteAccess(writable)
		selected.Finish = func(ctx context.Context, saved cliapp.ConfigSnapshot) (any, error) {
			return prepareVerifiedAliPanWrite(ctx, account, options, saved, writable)
		}
	}
	selected.Options, selected.Account = options, account.Name
	selected.Grant = aliPanWebsiteRecord{cliapp.AliPanWebsiteSource, candidate.ID, options.Account, options.Drive}
	return selected, nil
}

func prepareVerifiedAliPanWrite(ctx context.Context, account alipan.WebsiteAccount, opts aliPanWebsiteOptions, saved cliapp.ConfigSnapshot, writable bool) (aliPanWebsiteOptions, error) {
	opts, err := configureAliPanStaging(ctx, account, opts, saved, writable)
	if err != nil || !writable {
		return opts, err
	}
	protected, err := aliPanProtectedStaging(opts, saved.CredentialRecords())
	if err != nil {
		return opts, err
	}
	// The enclosing setup owns the browser and its grant lease.
	d, err := account.OpenBound(ctx, opts.Account, opts.Drive, opts.RootID, opts.Write, nil, func() error { return nil }, protected...)
	if err == nil {
		err = d.Close()
	}
	return opts, err
}

func openLanZouMount(ctx context.Context, id, root string) (core.Driver, error) {
	return reopenWebsite(id, func(read func() ([]byte, error)) (lanZouGrant, string, error) {
		grant, err := loadLanZouGrant(read, root)
		return grant, id, err
	}, func(grant lanZouGrant, binary string, options []chromedp.ExecAllocatorOption, profile string, closeGrant func() error) (core.Driver, error) {
		return cliapp.NativeDriver(openLanZouDriver(ctx, binary, options, profile, grant, closeGrant))
	})
}

func openLanZouDriver(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string, bound lanZouGrant, closeGrant func() error) (_ *lanzou.Driver, err error) {
	site, err := openLanZouWebsite(ctx, binary, options, profile)
	if err != nil {
		return nil, err
	}
	closeBrowser := site.Release
	defer func() {
		if err != nil {
			err = errors.Join(err, closeBrowser())
		}
	}()
	site.RootID, site.Account = bound.Root, bound.Account
	if closeGrant != nil {
		site.Release = func() error { return errors.Join(closeBrowser(), closeGrant()) }
	}
	return lanzou.OpenWebsite(ctx, site)
}

type aliPanWebsiteOptions struct {
	RootID  string                      `json:"root_id"`
	Account string                      `json:"account"`
	Drive   string                      `json:"drive_id"`
	Write   *alipan.WebsiteWriteOptions `json:"write,omitempty"`
}

type aliPanWebsiteRecord struct {
	Provider string `json:"provider"`
	Profile  string `json:"profile"`
	Account  string `json:"account"`
	Drive    string `json:"drive_id"`
}

func prepareAliPanWebsite(opts aliPanWebsiteOptions, _ string) (cliapp.MountSource, error) {
	if opts.Account == "" || opts.Drive == "" || opts.RootID == "" {
		return cliapp.MountSource{}, cliapp.InvalidConfig("The Aliyun Drive website mount needs a verified account, resource drive and folder.")
	}
	return cliapp.MountSource{
		ProbeOnChange: true,
		Audience:      cliapp.CredentialAudience{Origin: alipan.WebsiteURL, Account: opts.Account},
		Publication: core.PublicationCapabilities{
			Known: true, Create: opts.Write != nil, RequiresLength: opts.Write != nil, ObserveTarget: opts.Write != nil,
		},
		OpenManaged: func(ctx context.Context, id string) (core.Driver, error) {
			return openAliPanWebsiteMount(ctx, id, opts)
		},
	}, nil
}

type aliPanWebsiteSessionsKey struct{}

type aliPanWebsiteSession struct {
	account alipan.WebsiteAccount
	release func() error
	users   int
}

type aliPanWebsiteSessions struct {
	mu   sync.Mutex
	byID map[string]*aliPanWebsiteSession
}

func openAliPanWebsiteMount(ctx context.Context, id string, opts aliPanWebsiteOptions) (core.Driver, error) {
	if bindings, ok := ctx.Value(cliapp.MountBindingsKey{}).(map[any]any); ok {
		key := aliPanWebsiteSessionsKey{}
		sessions, _ := bindings[key].(*aliPanWebsiteSessions)
		if sessions == nil {
			sessions = &aliPanWebsiteSessions{byID: make(map[string]*aliPanWebsiteSession)}
			bindings[key] = sessions
		}
		sessions.mu.Lock()
		session := sessions.byID[id]
		if session != nil {
			session.users++
		}
		sessions.mu.Unlock()
		if session == nil {
			var err error
			session, err = loadAliPanWebsiteSession(ctx, id, opts)
			if err != nil {
				return nil, err
			}
			sessions.mu.Lock()
			sessions.byID[id] = session
			sessions.mu.Unlock()
		}
		release := sync.OnceValue(func() error {
			sessions.mu.Lock()
			session.users--
			last := session.users == 0
			if last {
				delete(sessions.byID, id)
			}
			sessions.mu.Unlock()
			if last {
				return session.release()
			}
			return nil
		})
		return session.open(ctx, opts, release)
	}
	session, err := loadAliPanWebsiteSession(ctx, id, opts)
	if err != nil {
		return nil, err
	}
	return session.open(ctx, opts, session.release)
}

func (s *aliPanWebsiteSession) open(ctx context.Context, opts aliPanWebsiteOptions, release func() error) (core.Driver, error) {
	protected, err := aliPanProtectedStaging(opts, cliapp.MountSourceRecords(ctx))
	if err != nil {
		return nil, errors.Join(err, release())
	}
	if opts.Write != nil {
		write := *opts.Write
		write.Recovery, err = aliPanRecovery(ctx, opts)
		if err != nil {
			return nil, errors.Join(err, release())
		}
		opts.Write = &write
	}
	d, err := s.account.OpenBound(ctx, opts.Account, opts.Drive, opts.RootID, opts.Write, nil, release, protected...)
	if err != nil {
		return nil, errors.Join(err, release())
	}
	return d, nil
}

func loadAliPanWebsiteSession(ctx context.Context, id string, opts aliPanWebsiteOptions) (*aliPanWebsiteSession, error) {
	return reopenWebsite(id, func(read func() ([]byte, error)) (aliPanWebsiteRecord, string, error) {
		record, err := readAliPanWebsite(read, opts)
		return record, record.Profile, err
	}, func(_ aliPanWebsiteRecord, binary string, options []chromedp.ExecAllocatorOption, profile string, closeGrant func() error) (*aliPanWebsiteSession, error) {
		site, err := openAliPanWebsite(ctx, binary, options, profile)
		if err != nil {
			return nil, err
		}
		account, err := site.Account(ctx)
		if err != nil {
			return nil, errors.Join(err, site.Release())
		}
		release := sync.OnceValue(func() error { return errors.Join(site.Release(), closeGrant()) })
		return &aliPanWebsiteSession{account: account, users: 1, release: release}, nil
	})
}

func readAliPanWebsite(read func() ([]byte, error), opts aliPanWebsiteOptions) (aliPanWebsiteRecord, error) {
	return readWebsiteGrant(read, func(record aliPanWebsiteRecord) bool {
		return record.Provider == cliapp.AliPanWebsiteSource && cliapp.ValidGrantID(record.Profile) &&
			record.Account == opts.Account && record.Drive == opts.Drive
	})
}
