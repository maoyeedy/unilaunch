package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// commandTimeout ends a CLI call that hangs, so the app can be used again. The
// CLI answers in about a second, also when it opens a project.
const commandTimeout = time.Minute

// Client talks to the unity CLI through a Runner.
type Client struct {
	exe    string
	runner Runner
}

// NewClient creates a Client; a nil runner defaults to ExecRunner.
func NewClient(exe string, runner Runner) *Client {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Client{exe: exe, runner: runner}
}

func mapRunnerError(ctx context.Context, err error) *CLIError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || (ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)) {
		return NewCLIError("TIMEOUT", "Unity CLI command timed out.")
	}
	if errors.Is(err, context.Canceled) || (ctx != nil && errors.Is(ctx.Err(), context.Canceled)) {
		return NewCLIError("CANCELLED", "Unity CLI command was cancelled.")
	}
	return NewCLIError("SPAWN_ERROR", err.Error())
}

func exitFailure(exitCode int, stderr []byte) *CLIError {
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		message = fmt.Sprintf("Unity CLI exited with code %d.", exitCode)
	}
	return NewCLIError(fmt.Sprintf("EXIT_%d", exitCode), message)
}

func listFailure(stdout, stderr []byte, exitCode int, parseErr error) error {
	if parseErr == nil {
		return nil
	}
	if exitCode != 0 && len(bytes.TrimSpace(stdout)) == 0 {
		return exitFailure(exitCode, stderr)
	}
	return parseErr
}

func (c *Client) run(ctx context.Context, args []string) ([]byte, []byte, int, error) {
	runner := c.runner
	if runner == nil {
		runner = ExecRunner{}
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	return runner.Run(ctx, c.exe, args)
}

// ListProjects loads all projects from Unity Hub.
func (c *Client) ListProjects(ctx context.Context) ([]Project, error) {
	stdout, stderr, exitCode, err := c.run(ctx, ListProjectsArgs())
	if err != nil {
		return nil, mapRunnerError(ctx, err)
	}
	projects, parseErr := ParseProjects(stdout)
	if parseErr != nil {
		return nil, listFailure(stdout, stderr, exitCode, parseErr)
	}
	return projects, nil
}

// ListEditors loads all installed editors.
func (c *Client) ListEditors(ctx context.Context) ([]Editor, error) {
	stdout, stderr, exitCode, err := c.run(ctx, ListEditorsArgs())
	if err != nil {
		return nil, mapRunnerError(ctx, err)
	}
	editors, parseErr := ParseEditors(stdout)
	if parseErr != nil {
		return nil, listFailure(stdout, stderr, exitCode, parseErr)
	}
	return editors, nil
}

// ListRunningEditors loads all running editor instances.
func (c *Client) ListRunningEditors(ctx context.Context) ([]RunningEditor, error) {
	stdout, stderr, exitCode, err := c.run(ctx, ListRunningEditorsArgs())
	if err != nil {
		return nil, mapRunnerError(ctx, err)
	}
	running, parseErr := ParseRunningEditors(stdout)
	if parseErr != nil {
		return nil, listFailure(stdout, stderr, exitCode, parseErr)
	}
	return running, nil
}

// OpenProject opens a project in its Unity editor.
func (c *Client) OpenProject(ctx context.Context, projectPath string) error {
	stdout, stderr, exitCode, err := c.run(ctx, OpenProjectArgs(projectPath))
	if err != nil {
		return mapRunnerError(ctx, err)
	}
	return ParseCommandResult(stdout, stderr, exitCode, false)
}

// SetPinned pins or unpins a project in Unity Hub.
func (c *Client) SetPinned(ctx context.Context, projectPath string, pinned bool) error {
	if strings.TrimSpace(projectPath) == "" {
		return NewCLIError("INVALID_PATH", "Project path cannot be empty.")
	}
	if strings.ContainsAny(projectPath, "*?[]") {
		return NewCLIError("INVALID_PATH", "Project path cannot contain wildcard characters (*, ?, [, ]).")
	}
	stdout, stderr, exitCode, err := c.run(ctx, SetPinnedArgs(projectPath, pinned))
	if err != nil {
		return mapRunnerError(ctx, err)
	}
	return ParseCommandResult(stdout, stderr, exitCode, false)
}

// RemoveProject removes a project from Unity Hub.
func (c *Client) RemoveProject(ctx context.Context, projectPath string) error {
	stdout, stderr, exitCode, err := c.run(ctx, RemoveProjectArgs(projectPath))
	if err != nil {
		return mapRunnerError(ctx, err)
	}
	return ParseCommandResult(stdout, stderr, exitCode, true)
}

// AddProject adds a project to Unity Hub.
func (c *Client) AddProject(ctx context.Context, projectPath string) error {
	stdout, stderr, exitCode, err := c.run(ctx, AddProjectArgs(projectPath))
	if err != nil {
		return mapRunnerError(ctx, err)
	}
	return ParseCommandResult(stdout, stderr, exitCode, false)
}

// CloseProject closes a running project's editor.
func (c *Client) CloseProject(ctx context.Context, projectPath string) error {
	stdout, stderr, exitCode, err := c.run(ctx, CloseProjectArgs(projectPath))
	if err != nil {
		return mapRunnerError(ctx, err)
	}
	return ParseCommandResult(stdout, stderr, exitCode, false)
}

// Load fetches projects, editors and running instances concurrently.
func Load(ctx context.Context, c *Client) Snapshot {
	var snap Snapshot
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		snap.Projects, snap.ProjectsErr = c.ListProjects(ctx)
		for i := range snap.Projects {
			snap.Projects[i].HasSolution = FindSolutionFile(snap.Projects[i].Path) != ""
		}
	}()
	go func() {
		defer wg.Done()
		snap.Editors, snap.EditorsErr = c.ListEditors(ctx)
	}()
	go func() {
		defer wg.Done()
		snap.Running, snap.RunningErr = c.ListRunningEditors(ctx)
	}()
	wg.Wait()
	snap.LoadedAt = time.Now()
	snap.Correlate()
	return snap
}
