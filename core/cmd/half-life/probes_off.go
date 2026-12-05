//go:build !tools

package main

import (
	"context"
	"errors"
)

// runProbes: the one-off checks used while building are not in this build
// (go run -tags tools ./cmd/half-life probe NAME).
func runProbes(context.Context, Config, []string) error {
	return errors.New("the probes are not in this build")
}
