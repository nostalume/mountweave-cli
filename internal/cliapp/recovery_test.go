package cliapp

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/nostalume/mountweave"
)

func TestFileRecoveryKeepsMountFromFailureSide(t *testing.T) {
	uncertain := errors.New("test: uncertain authorization refresh")
	at, other := "/team's files", "/other"
	saved := ConfigSnapshot{entry: filepath.Join(t.TempDir(), "mount config.json"), Value: Config{Mounts: []MountRecord{{At: at}, {At: other}}}}
	targets := []core.Address{core.Path(at + "/entry"), core.Path(other + "/entry")}
	for _, tc := range []struct {
		side core.ResultSide
		at   string
	}{
		{core.SourceSide, at},
		{core.TargetSide, other},
		{},
	} {
		calls := 0
		app := &App{projectProblem: func(err error) *Problem {
			calls++
			if errors.Is(err, uncertain) {
				return RotationRecoveryProblem()
			}
			return nil
		}}
		failed := &core.OperationError{Side: tc.side, Cause: core.Fail(core.UpstreamAccessDenied, uncertain)}
		err := app.fileError(saved, targets, failed, "", "")
		got := AppProblem(app, err)
		var action string
		if tc.at != "" {
			action = MountEditAction(saved.entry, tc.at) + "\n"
		}
		if !errors.Is(err, uncertain) || got.Code != RotationRecoveryProblem().Code ||
			got.NextAction != action+RotationRecoveryProblem().NextAction || calls != 1 {
			t.Errorf("side %q: %q after %d projections, error %v", tc.side, strings.TrimSpace(got.NextAction), calls, err)
		}
	}
}
