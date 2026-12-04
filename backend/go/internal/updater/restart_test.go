package updater

import (
	"context"
	"testing"
)

func TestExitForRestartStopsEngineFirst(t *testing.T) {
	stopped := false
	ctx := WithBeforeRestart(context.Background(), func() { stopped = true })
	exited := false
	exitForRestart(context.WithoutCancel(ctx), func(code int) {
		if code != 0 || !stopped {
			t.Fatalf("exit code = %d, engine stopped = %v", code, stopped)
		}
		exited = true
	})
	if !exited {
		t.Fatal("restart did not exit")
	}
}
