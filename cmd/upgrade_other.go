//go:build !darwin && !windows

package cmd

import (
	"context"
	"errors"
)

const upgradeCovers = "Only Mac and Windows can do this so far."

func findUpgrades(context.Context) ([]upgrade, error) { return nil, errors.New("not here") }

func installUpgrade(context.Context, upgrade) error { return errors.New("not here") }
