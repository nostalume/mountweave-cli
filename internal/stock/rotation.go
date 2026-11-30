package stock

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	core "github.com/nostalume/mountweave"
	"github.com/nostalume/mountweave-cli/internal/cliapp"
	"github.com/nostalume/mountweave/drivers/alipan"
	"github.com/nostalume/mountweave/drivers/alipan/credential"
	"github.com/nostalume/mountweave/drivers/lanzou"
	"github.com/nostalume/mountweave/drivers/pan115"
)

func projectSourceProblem(err error) *cliapp.Problem {
	switch {
	case errors.Is(err, lanzou.ErrWebsiteAccountUnverified):
		return &cliapp.Problem{Code: string(core.UpstreamAccessDenied), Message: "LanZou could not verify the account for this mount."}
	case errors.Is(err, credential.ErrPersistence):
		return &cliapp.Problem{Code: "credential_unavailable", Message: "The authorization checkpoint could not be saved.", NextAction: "Check the protected credential store for this user."}
	case errors.Is(err, credential.ErrRefreshUncertain):
		return cliapp.RotationRecoveryProblem()
	}
	return nil
}

func rotationCheckpoint(g cliapp.OAuthGrant) credential.Record {
	return credential.Record{Pending: g.Pending,
		Token: credential.Token{Access: g.Access, Refresh: g.Refresh, ExpiresAt: g.Expires}}
}

func acquireRotation(id string, decode func([]byte, string) (cliapp.OAuthGrant, error),
	refresh func(context.Context, cliapp.OAuthClient, string) (credential.Token, error)) (cliapp.OAuthGrant, *credential.Source, func() error, error) {
	lease, err := cliapp.AcquireGrant(id, false)
	if err != nil {
		return cliapp.OAuthGrant{}, nil, nil, err
	}
	data, err := lease.Read()
	var g cliapp.OAuthGrant
	if err == nil {
		g, err = decode(data, id)
		clear(data)
	}
	var source *credential.Source
	if err == nil {
		source, err = credential.New(rotationCheckpoint(g), func(ctx context.Context, previous string) (credential.Token, error) {
			return refresh(ctx, g.OAuthClient, previous)
		}, func(ctx context.Context, record credential.Record) error {
			g.Access, g.Refresh, g.Expires, g.Pending = record.Token.Access, record.Token.Refresh, record.Token.ExpiresAt, record.Pending
			_, err := g.Save(ctx, lease, true)
			return err
		})
	}
	if err != nil {
		return cliapp.OAuthGrant{}, nil, nil, errors.Join(err, lease.Lock.Close())
	}
	return g, source, sync.OnceValue(lease.Lock.Close), nil
}

type managed115 struct {
	*pan115.Driver
	closeAuthorization func() error
}

func (d *managed115) Close() error {
	return errors.Join(d.Driver.Close(), d.closeAuthorization())
}

func openManaged115(ctx context.Context, opts pan115.Options, id string) (core.Driver, error) {
	_, tokens, release, err := acquireRotation(id, pan115Authorization.DecodeGrant, func(ctx context.Context, _ cliapp.OAuthClient, refresh string) (credential.Token, error) {
		token, err := pan115.AuthorizationClient(cliapp.ReadOAuthResponse).Refresh(ctx, refresh)
		return credential.Token(token), authorization115Error(err)
	})
	if err != nil {
		return nil, err
	}
	closeAuthorization := func() error { return errors.Join(tokens.Close(), release()) }
	opts.AccessToken = tokens.Access
	d, err := pan115.Open(ctx, opts)
	if d == nil {
		return nil, errors.Join(err, closeAuthorization())
	}
	return &managed115{Driver: d, closeAuthorization: closeAuthorization}, err
}

func probeAliPanAuthorization(ctx context.Context, m cliapp.MountRecord, fresh cliapp.OAuthGrant) error {
	var opts alipan.Options
	if err := cliapp.DecodeObject(m.Options, &opts); err != nil {
		return err
	}
	drives, _ := fresh.SetupData.(alipan.DriveInfo)
	auth := alipan.Authorization{Drives: drives, Scopes: fresh.Scopes,
		Token: credential.Token{Access: fresh.Access, ExpiresAt: fresh.Expires}}
	return projectAliPanOAuth(auth.VerifyRoot(ctx, opts))
}

var verifyAliPanRoot = cliapp.VerifyNativeRoot(core.NativeChildren(core.NativePath("/")))

type managedAliPan struct {
	*alipan.Driver
	release func() error
}

func (d *managedAliPan) Close() error {
	// Native Close waits for the refresh writer even when it reports a failed checkpoint.
	return errors.Join(d.Driver.Close(), d.release())
}

func openManagedAliPan(ctx context.Context, opts alipan.Options, id string) (core.Driver, error) {
	grant, source, release, err := acquireAliPanAuthorization(id)
	if err != nil {
		return nil, err
	}
	if opts.PartSize > 0 && !slices.Contains(grant.Scopes, alipan.WriteScope) {
		return nil, errors.Join(cliapp.AuthorizationScopeConflict(), source.Close(), release())
	}
	opts.Client, opts.Credentials = &http.Client{}, source
	d, err := alipan.Open(ctx, opts)
	if d == nil {
		return nil, errors.Join(err, source.Close(), release())
	}
	return &managedAliPan{Driver: d, release: release}, err
}

func acquireAliPanAuthorization(id string) (cliapp.OAuthGrant, *credential.Source, func() error, error) {
	return acquireRotation(id, decodeAliPanGrant, func(ctx context.Context, app cliapp.OAuthClient, refresh string) (credential.Token, error) {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		oauth := aliPanOAuth(app)
		if app.ClientSecret != "" {
			return oauth.Refresh(ctx, refresh)
		}
		token, err := oauth.RefreshScan(ctx, refresh)
		return token, projectAliPanOAuth(err)
	})
}

func decodeAliPanGrant(data []byte, id string) (cliapp.OAuthGrant, error) {
	var stored struct {
		cliapp.OAuthGrant
		Checkpoint json.RawMessage `json:"checkpoint"`
	}
	defer func() { clear(stored.Checkpoint) }()
	if err := json.Unmarshal(data, &stored); err != nil || stored.ID != id || stored.Account == "" || stored.ClientID == "" {
		return cliapp.OAuthGrant{}, cliapp.GrantUnavailable()
	}
	grant := stored.OAuthGrant
	if grant.Provider == "" {
		var checkpoint credential.Record
		if err := json.Unmarshal(stored.Checkpoint, &checkpoint); err != nil {
			return cliapp.OAuthGrant{}, cliapp.GrantUnavailable()
		}
		grant.Provider = "alipan"
		grant.Label = aliPanGrantLabel("", grant)
		grant.Access, grant.Refresh, grant.Expires, grant.Pending = checkpoint.Token.Access, checkpoint.Token.Refresh, checkpoint.Token.ExpiresAt, checkpoint.Pending
	}
	if grant.Provider != "alipan" || grant.Refresh == "" {
		return cliapp.OAuthGrant{}, cliapp.GrantUnavailable()
	}
	return grant, nil
}
