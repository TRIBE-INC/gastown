// Package plugin provides plugin discovery and management for Gas Town.
package plugin

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// DefaultLifecycleTimeout is the default timeout for lifecycle plugin execution.
const DefaultLifecycleTimeout = 5 * time.Second

// LifecycleExecutor handles inline execution of lifecycle plugins.
// Unlike periodic plugins (dog dispatch), lifecycle plugins run synchronously
// and return context for injection into agent sessions.
type LifecycleExecutor struct {
	scanner  *Scanner
	townRoot string
}

// NewLifecycleExecutor creates a new lifecycle executor.
func NewLifecycleExecutor(townRoot string, rigNames []string) *LifecycleExecutor {
	return &LifecycleExecutor{
		scanner:  NewScanner(townRoot, rigNames),
		townRoot: townRoot,
	}
}

// LifecycleResult holds the result of a lifecycle plugin execution.
type LifecycleResult struct {
	PluginName string
	Output     string
	Error      error
	Duration   time.Duration
}

// ExecuteForEvent finds and runs all plugins matching the lifecycle event.
// Returns combined context from all successful plugins.
// Failures are logged but don't stop other plugins from running.
func (e *LifecycleExecutor) ExecuteForEvent(event string, env map[string]string) (string, []LifecycleResult) {
	if !IsLifecycleEvent(event) {
		return "", nil
	}

	plugins, err := e.getPluginsForEvent(event)
	if err != nil {
		return "", []LifecycleResult{{Error: err}}
	}

	if len(plugins) == 0 {
		return "", nil
	}

	var results []LifecycleResult
	var context strings.Builder

	for _, p := range plugins {
		result := e.executePlugin(p, env)
		results = append(results, result)

		if result.Error == nil && result.Output != "" {
			if context.Len() > 0 {
				context.WriteString("\n\n")
			}
			context.WriteString(result.Output)
		}
	}

	return context.String(), results
}

// getPluginsForEvent returns all plugins that match the given lifecycle event.
func (e *LifecycleExecutor) getPluginsForEvent(event string) ([]*Plugin, error) {
	allPlugins, err := e.scanner.DiscoverAll()
	if err != nil {
		return nil, fmt.Errorf("discovering plugins: %w", err)
	}

	var matching []*Plugin
	for _, p := range allPlugins {
		if p.Gate != nil && p.Gate.Type == GateEvent && p.Gate.On == event {
			matching = append(matching, p)
		}
	}

	return matching, nil
}

// executePlugin runs a single lifecycle plugin and returns its output.
func (e *LifecycleExecutor) executePlugin(p *Plugin, env map[string]string) LifecycleResult {
	start := time.Now()
	result := LifecycleResult{PluginName: p.Name}

	// Determine timeout from plugin config or use default
	timeout := e.getTimeout(p)

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Look for executable hook script in plugin directory
	hookScript := e.findHookScript(p)
	if hookScript == "" {
		// No hook script - plugin provides instructions only, no executable
		result.Duration = time.Since(start)
		return result
	}

	// Build environment
	cmdEnv := os.Environ()
	for k, v := range env {
		cmdEnv = append(cmdEnv, fmt.Sprintf("%s=%s", k, v))
	}
	// Add plugin-specific env vars
	cmdEnv = append(cmdEnv,
		fmt.Sprintf("GT_PLUGIN_NAME=%s", p.Name),
		fmt.Sprintf("GT_PLUGIN_PATH=%s", p.Path),
		fmt.Sprintf("GT_TOWN_ROOT=%s", e.townRoot),
	)
	// Add config values as env vars (GT_CONFIG_<KEY>)
	for k, v := range p.Config {
		envKey := fmt.Sprintf("GT_CONFIG_%s", strings.ToUpper(k))
		cmdEnv = append(cmdEnv, fmt.Sprintf("%s=%v", envKey, v))
	}

	// Execute hook script
	cmd := exec.CommandContext(ctx, hookScript) //nolint:gosec // G204: hookScript is from trusted plugin directory
	cmd.Dir = p.Path
	cmd.Env = cmdEnv

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	result.Duration = time.Since(start)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			result.Error = fmt.Errorf("plugin timed out after %v", timeout)
		} else {
			result.Error = fmt.Errorf("plugin failed: %w (stderr: %s)", err, stderr.String())
		}
		return result
	}

	result.Output = strings.TrimSpace(stdout.String())
	return result
}

// getTimeout returns the timeout for a plugin from its config or the default.
func (e *LifecycleExecutor) getTimeout(p *Plugin) time.Duration {
	if p.Config == nil {
		return DefaultLifecycleTimeout
	}

	// Check for timeout_ms in config
	if v, ok := p.Config["timeout_ms"]; ok {
		switch t := v.(type) {
		case int64:
			return time.Duration(t) * time.Millisecond
		case float64:
			return time.Duration(t) * time.Millisecond
		case int:
			return time.Duration(t) * time.Millisecond
		}
	}

	// Check for timeout as duration string
	if v, ok := p.Config["timeout"]; ok {
		if s, ok := v.(string); ok {
			if d, err := time.ParseDuration(s); err == nil {
				return d
			}
		}
	}

	return DefaultLifecycleTimeout
}

// findHookScript looks for an executable hook script in the plugin directory.
// Checks for: hook.sh, hook, run.sh, run (in that order).
func (e *LifecycleExecutor) findHookScript(p *Plugin) string {
	candidates := []string{"hook.sh", "hook", "run.sh", "run"}

	for _, name := range candidates {
		path := filepath.Join(p.Path, name)
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		// Check if executable
		if info.Mode().Perm()&0111 != 0 {
			return path
		}
	}

	return ""
}

// HasPluginsForEvent returns true if any plugins are registered for the event.
func (e *LifecycleExecutor) HasPluginsForEvent(event string) bool {
	plugins, err := e.getPluginsForEvent(event)
	if err != nil {
		return false
	}
	return len(plugins) > 0
}
