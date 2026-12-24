//go:build !darwin && !windows

package cmd

import (
	"context"
	"errors"
)

func currentNetwork(context.Context) (network, error) {
	return network{}, errors.New("not supported")
}
