package plugin

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsLifecycleEvent(t *testing.T) {
	tests := []struct {
		event    string
		expected bool
	}{
		{EventOnSpawn, true},
		{EventOnHandoff, true},
		{EventOnPlanning, true},
		{EventOnMerge, true},
		{EventStartup, false},
		{"cooldown", false},
		{"manual", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.event, func(t *testing.T) {
			if got := IsLifecycleEvent(tt.event); got != tt.expected {
				t.Errorf("IsLifecycleEvent(%q) = %v, want %v", tt.event, got, tt.expected)
			}
		})
	}
}

func TestLifecycleExecutor_NoPlugins(t *testing.T) {
	// Create empty town root
	townRoot := t.TempDir()
	os.MkdirAll(filepath.Join(townRoot, "plugins"), 0755)

	executor := NewLifecycleExecutor(townRoot, nil)

	context, results := executor.ExecuteForEvent(EventOnSpawn, nil)

	if context != "" {
		t.Errorf("expected empty context, got %q", context)
	}
	if len(results) != 0 {
		t.Errorf("expected no results, got %d", len(results))
	}
}

func TestLifecycleExecutor_NonLifecycleEvent(t *testing.T) {
	townRoot := t.TempDir()
	executor := NewLifecycleExecutor(townRoot, nil)

	// Non-lifecycle events should return immediately
	context, results := executor.ExecuteForEvent("startup", nil)

	if context != "" {
		t.Errorf("expected empty context for non-lifecycle event, got %q", context)
	}
	if results != nil {
		t.Errorf("expected nil results for non-lifecycle event, got %v", results)
	}
}

func TestLifecycleExecutor_PluginWithHook(t *testing.T) {
	townRoot := t.TempDir()

	// Create a test plugin with a hook script
	pluginDir := filepath.Join(townRoot, "plugins", "test-plugin")
	os.MkdirAll(pluginDir, 0755)

	// Write plugin.md
	pluginMD := `+++
name = "test-plugin"
description = "Test lifecycle plugin"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
timeout_ms = 1000
+++

# Test Plugin

This is a test plugin for lifecycle events.
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	// Write hook script that outputs context
	hookScript := `#!/bin/sh
echo "## Test Context"
echo ""
echo "Hook bead: $HOOK_BEAD"
echo "Rig: $RIG"
`
	hookPath := filepath.Join(pluginDir, "hook.sh")
	if err := os.WriteFile(hookPath, []byte(hookScript), 0755); err != nil {
		t.Fatalf("failed to write hook.sh: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)

	env := map[string]string{
		"HOOK_BEAD": "gt-abc12",
		"RIG":       "gastown",
	}

	context, results := executor.ExecuteForEvent(EventOnSpawn, env)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	result := results[0]
	if result.Error != nil {
		t.Errorf("unexpected error: %v", result.Error)
	}
	if result.PluginName != "test-plugin" {
		t.Errorf("expected plugin name 'test-plugin', got %q", result.PluginName)
	}

	// Check context contains expected output
	if context == "" {
		t.Error("expected non-empty context")
	}
	if !contains(context, "Hook bead: gt-abc12") {
		t.Errorf("context missing hook bead, got: %s", context)
	}
	if !contains(context, "Rig: gastown") {
		t.Errorf("context missing rig, got: %s", context)
	}
}

func TestLifecycleExecutor_PluginTimeout(t *testing.T) {
	townRoot := t.TempDir()

	// Create a plugin that sleeps longer than timeout
	pluginDir := filepath.Join(townRoot, "plugins", "slow-plugin")
	os.MkdirAll(pluginDir, 0755)

	pluginMD := `+++
name = "slow-plugin"
description = "Slow plugin for timeout testing"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
timeout_ms = 100
+++

# Slow Plugin
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	// Hook that sleeps for 2 seconds
	hookScript := `#!/bin/sh
sleep 2
echo "done"
`
	if err := os.WriteFile(filepath.Join(pluginDir, "hook.sh"), []byte(hookScript), 0755); err != nil {
		t.Fatalf("failed to write hook.sh: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)

	start := time.Now()
	_, results := executor.ExecuteForEvent(EventOnSpawn, nil)
	elapsed := time.Since(start)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	result := results[0]
	if result.Error == nil {
		t.Error("expected timeout error, got nil")
	}
	if !contains(result.Error.Error(), "timed out") {
		t.Errorf("expected timeout error, got: %v", result.Error)
	}

	// Should have timed out quickly, not waited for full sleep
	if elapsed > 500*time.Millisecond {
		t.Errorf("timeout took too long: %v", elapsed)
	}
}

func TestLifecycleExecutor_PluginWithoutHook(t *testing.T) {
	townRoot := t.TempDir()

	// Create a plugin without a hook script (instructions only)
	pluginDir := filepath.Join(townRoot, "plugins", "instructions-only")
	os.MkdirAll(pluginDir, 0755)

	pluginMD := `+++
name = "instructions-only"
description = "Plugin with instructions but no hook"
version = 1

[gate]
type = "event"
on = "on_spawn"
+++

# Instructions Only

This plugin provides instructions for manual execution.
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)

	_, results := executor.ExecuteForEvent(EventOnSpawn, nil)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	result := results[0]
	if result.Error != nil {
		t.Errorf("unexpected error: %v", result.Error)
	}
	if result.Output != "" {
		t.Errorf("expected empty output for plugin without hook, got %q", result.Output)
	}
}

func TestLifecycleExecutor_MultiplePlugins(t *testing.T) {
	townRoot := t.TempDir()

	// Create two plugins for the same event
	for i, name := range []string{"plugin-a", "plugin-b"} {
		pluginDir := filepath.Join(townRoot, "plugins", name)
		os.MkdirAll(pluginDir, 0755)

		pluginMD := `+++
name = "` + name + `"
description = "Test plugin"
version = 1

[gate]
type = "event"
on = "on_spawn"
+++

# Plugin
`
		if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
			t.Fatalf("failed to write plugin.md: %v", err)
		}

		hookScript := "#!/bin/sh\necho \"Context from " + name + " (index " + string(rune('0'+i)) + ")\""
		if err := os.WriteFile(filepath.Join(pluginDir, "hook.sh"), []byte(hookScript), 0755); err != nil {
			t.Fatalf("failed to write hook.sh: %v", err)
		}
	}

	executor := NewLifecycleExecutor(townRoot, nil)

	context, results := executor.ExecuteForEvent(EventOnSpawn, nil)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	// Both plugins should have run successfully
	for _, result := range results {
		if result.Error != nil {
			t.Errorf("plugin %s failed: %v", result.PluginName, result.Error)
		}
	}

	// Context should contain output from both
	if !contains(context, "plugin-a") || !contains(context, "plugin-b") {
		t.Errorf("context missing plugin output: %s", context)
	}
}

func TestLifecycleExecutor_HasPluginsForEvent(t *testing.T) {
	townRoot := t.TempDir()

	// Create a plugin for on_spawn only
	pluginDir := filepath.Join(townRoot, "plugins", "spawn-plugin")
	os.MkdirAll(pluginDir, 0755)

	pluginMD := `+++
name = "spawn-plugin"
version = 1

[gate]
type = "event"
on = "on_spawn"
+++
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)

	if !executor.HasPluginsForEvent(EventOnSpawn) {
		t.Error("expected HasPluginsForEvent(on_spawn) to be true")
	}
	if executor.HasPluginsForEvent(EventOnHandoff) {
		t.Error("expected HasPluginsForEvent(on_handoff) to be false")
	}
	if executor.HasPluginsForEvent(EventOnPlanning) {
		t.Error("expected HasPluginsForEvent(on_planning) to be false")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
