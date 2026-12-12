//go:build !windows

package main

import (
	"context"
	"fmt"
)

func isRunningAsService() bool {
	return false
}

func runAsWindowsService(runFn func(ctx context.Context) error) error {
	return runFn(context.Background())
}

func handleServiceControl(action, _ string) error {
	return fmt.Errorf("-svc %q is only supported on Windows", action)
}
