// Package tui implements the Bubble Tea user interface for unilaunch.
package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/maoyeedy/unilaunch/internal/core"
	"github.com/maoyeedy/unilaunch/internal/ui"
)

// Run owns the Bubble Tea lifecycle for the interactive launcher.
func Run(ctx context.Context, client *core.Client, snapshot core.Snapshot) error {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cfg := modelConfig{colors: ui.DetectColors()}
	_, err := tea.NewProgram(newModel(runCtx, cancel, client, snapshot, cfg), cfg.colors.Options()...).Run()
	if err != nil && !errors.Is(err, tea.ErrInterrupted) {
		return err
	}
	return nil
}
