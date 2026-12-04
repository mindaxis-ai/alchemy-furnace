package updater

import "context"

type beforeRestartKey struct{}

// WithBeforeRestart sets the desktop cleanup to run after update handoff succeeds.
func WithBeforeRestart(ctx context.Context, cleanup func()) context.Context {
	return context.WithValue(ctx, beforeRestartKey{}, cleanup)
}

func exitForRestart(ctx context.Context, exit func(int)) {
	if cleanup, ok := ctx.Value(beforeRestartKey{}).(func()); ok {
		cleanup()
	}
	exit(0)
}
