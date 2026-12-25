//go:build !darwin && !windows

package cmd

import (
	"context"
	"errors"
)

const adminNote = ""

func secureFixFor(finding, bool) (secureFix, bool) { return secureFix{}, false }

func runAsAdmin(context.Context, []string) error { return errors.New("not here") }
