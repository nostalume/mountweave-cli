// Package website manages isolated browser processes and private profile directories.
package website

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
)

var (
	ErrBrowserMissing  = errors.New(BrowserUnavailable)
	ErrSignInStart     = errors.New("The browser could not open a separate sign-in window.")
	ErrSignInExit      = errors.New("The sign-in browser closed unexpectedly.")
	ErrLaunch          = errors.New("The browser could not open an isolated website session.")
	ErrLaunchTimeout   = errors.New("Timed out opening an isolated website session.")
	ErrClose           = errors.New("website browser did not close cleanly")
	ErrUnsafeDirectory = errors.New("website profile directory is unavailable or unsafe")
)

// SignIn opens a visible browser in the provided private profile. The caller
// supplies confirmation that the user has signed in and closed the window.
func SignIn(ctx context.Context, binary, profile, page string, confirm func() error, out io.Writer) error {
	if binary == "" {
		return ErrBrowserMissing
	}
	if _, err := fmt.Fprintf(out, "Opening %s for sign-in.\n", filepath.Base(binary)); err != nil {
		return err
	}
	login, stop := context.WithCancel(ctx)
	cmd := exec.CommandContext(login, binary, "--user-data-dir="+profile, "--no-first-run",
		"--no-default-browser-check", "--disable-background-mode", page)
	if err := cmd.Start(); err != nil {
		stop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrSignInStart
	}
	done := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()
	defer func() {
		stop()
		<-done
	}()
	for {
		if err := confirm(); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if exitErr != nil {
				return ErrSignInExit
			}
			return nil
		case <-time.After(time.Second):
			if _, err := fmt.Fprintln(out, "The sign-in window is still open or the browser is still exiting. Finish closing it, then try again."); err != nil {
				return err
			}
		}
	}
}

// Launch opens an isolated browser and its initial tab without navigating.
// The caller owns the tab until close returns. The context bounds startup.
func Launch(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string, contextOptions ...chromedp.ContextOption) (context.Context, func() error, error) {
	return launch(ctx, binary, options, profile, false, contextOptions...)
}

// LaunchWithSessionCookies retains the dedicated profile's session cookies
// through the browser's native session restore. It opens a fresh tab. The
// caller must supply a private profile dedicated to a single website.
func LaunchWithSessionCookies(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string, contextOptions ...chromedp.ContextOption) (context.Context, func() error, error) {
	return launch(ctx, binary, options, profile, true, contextOptions...)
}

func launch(ctx context.Context, binary string, options []chromedp.ExecAllocatorOption, profile string, restoreCookies bool, contextOptions ...chromedp.ContextOption) (context.Context, func() error, error) {
	if binary == "" {
		return nil, nil, ErrBrowserMissing
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	options = append([]chromedp.ExecAllocatorOption{chromedp.Flag("headless", "new")}, options...)
	options = append(options, chromedp.ExecPath(binary), chromedp.UserDataDir(profile), chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck)
	if restoreCookies {
		options = append(options, chromedp.Flag("restore-last-session", true), chromedp.Flag("no-startup-window", true))
	}
	startup, stopStartup := context.WithTimeout(ctx, 15*time.Second)
	defer stopStartup()
	owner, stopOwner := context.WithCancel(context.Background())
	cancelOnStartupFailure := context.AfterFunc(startup, stopOwner)
	allocator, release := chromedp.NewExecAllocator(owner, options...)
	browser, stopBrowser := chromedp.NewContext(allocator, contextOptions...)
	tab, stopTab, err := initialTab(browser, restoreCookies)
	cancelOnStartupFailure()

	releaseBrowser := func() {
		stopOwner()
		stopTab()
		stopBrowser()
		release()
	}
	if err != nil || startup.Err() != nil {
		releaseBrowser()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if errors.Is(startup.Err(), context.DeadlineExceeded) {
			return nil, nil, ErrLaunchTimeout
		}
		return nil, nil, ErrLaunch
	}
	close := sync.OnceValue(func() error {
		defer releaseBrowser()
		if browser.Err() != nil {
			// Join the dedicated allocator even after a CDP disconnect,
			// before the caller can release the profile.
			return nil
		}
		closing, done := context.WithTimeout(browser, 5*time.Second)
		defer done()
		err := chromedp.Cancel(closing)
		// An expired graceful-close budget falls back to stopping and joining
		// the owned allocator. A completed reap is still a successful close.
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			return ErrClose
		}
		return nil
	})
	return tab, close, nil
}

func initialTab(browser context.Context, restoreCookies bool) (context.Context, func(), error) {
	tab, stopTab := browser, func() {}
	if restoreCookies {
		open, err := chromedp.CallBrowser(browser, target.GetTargets, target.GetTargetsParams{})
		if err != nil {
			return tab, stopTab, err
		}
		for _, info := range open.TargetInfos {
			if info.Type == "page" && info.URL != "about:blank" {
				return tab, stopTab, ErrLaunch
			}
		}
		page, err := chromedp.CallBrowser(browser, target.CreateTarget, target.CreateTargetParams{
			URL: "about:blank", NewWindow: new(true),
		})
		if err != nil {
			return tab, stopTab, err
		}
		tab, stopTab = chromedp.NewContext(browser, chromedp.WithTargetID(page.TargetID))
	}
	return tab, stopTab, chromedp.Do(tab)
}
