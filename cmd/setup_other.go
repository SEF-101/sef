//go:build !darwin && !windows

package cmd

import (
	"context"
	"errors"
	"io"
)

func packageName(setupApp) string { return "" }

func installedApps(context.Context, []setupApp) (map[string]bool, error) { return nil, nil }

func prepareInstaller(context.Context, io.Reader, io.Writer, bool) error { return nil }

func installApp(context.Context, setupApp) error {
	return errors.New("this only works on Mac and Windows")
}
