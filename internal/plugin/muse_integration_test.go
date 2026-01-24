package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMusePluginDiscovery verifies the actual MUSE plugin can be discovered.
func TestMusePluginDiscovery(t *testing.T) {
	// Get path to actual MUSE plugin in repo
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get working directory: %v", err)
	}

	// Navigate from internal/plugin to repo root
	repoRoot := filepath.Join(cwd, "..", "..")
	musePluginPath := filepath.Join(repoRoot, "plugins", "muse", "plugin.md")

	// Check if MUSE plugin exists in repo
	if _, err := os.Stat(musePluginPath); os.IsNotExist(err) {
		t.Skip("MUSE plugin not found in repo, skipping integration test")
	}

	// Read and parse the actual plugin
	content, err := os.ReadFile(musePluginPath)
	if err != nil {
		t.Fatalf("failed to read MUSE plugin: %v", err)
	}

	plugin, err := parsePluginMD(content, filepath.Dir(musePluginPath), LocationRig, "gastown")
	if err != nil {
		t.Fatalf("failed to parse MUSE plugin: %v", err)
	}

	// Verify plugin metadata
	if plugin.Name != "muse" {
		t.Errorf("expected plugin name 'muse', got %q", plugin.Name)
	}

	if plugin.Gate == nil {
		t.Fatal("MUSE plugin should have a gate")
	}

	if plugin.Gate.Type != GateEvent {
		t.Errorf("expected gate type 'event', got %q", plugin.Gate.Type)
	}

	if plugin.Gate.On != EventOnSpawn {
		t.Errorf("expected gate on 'on_spawn', got %q", plugin.Gate.On)
	}

	// Verify config section
	if plugin.Config == nil {
		t.Fatal("MUSE plugin should have a config section")
	}

	// Check expected config keys
	expectedKeys := []string{"tribe_cli", "timeout_ms", "max_results", "include_kb", "project_filter"}
	for _, key := range expectedKeys {
		if _, ok := plugin.Config[key]; !ok {
			t.Errorf("expected config key %q not found", key)
		}
	}

	// Check specific config values
	if v, ok := plugin.Config["tribe_cli"]; !ok || v != "tribe" {
		t.Errorf("expected tribe_cli='tribe', got %v", v)
	}

	if v, ok := plugin.Config["timeout_ms"]; !ok {
		t.Error("expected timeout_ms config")
	} else {
		// TOML parses integers as int64
		switch timeout := v.(type) {
		case int64:
			if timeout != 5000 {
				t.Errorf("expected timeout_ms=5000, got %d", timeout)
			}
		case float64:
			if timeout != 5000 {
				t.Errorf("expected timeout_ms=5000, got %f", timeout)
			}
		default:
			t.Errorf("unexpected timeout_ms type: %T", v)
		}
	}

	if v, ok := plugin.Config["max_results"]; !ok {
		t.Error("expected max_results config")
	} else {
		switch mr := v.(type) {
		case int64:
			if mr != 5 {
				t.Errorf("expected max_results=5, got %d", mr)
			}
		case float64:
			if mr != 5 {
				t.Errorf("expected max_results=5, got %f", mr)
			}
		default:
			t.Errorf("unexpected max_results type: %T", v)
		}
	}

	if v, ok := plugin.Config["include_kb"]; !ok || v != true {
		t.Errorf("expected include_kb=true, got %v", v)
	}

	// Verify hook script exists and is executable
	hookPath := filepath.Join(filepath.Dir(musePluginPath), "hook.sh")
	info, err := os.Stat(hookPath)
	if err != nil {
		t.Fatalf("MUSE hook.sh not found: %v", err)
	}

	if info.Mode().Perm()&0111 == 0 {
		t.Error("MUSE hook.sh is not executable")
	}
}

// TestMusePluginLifecycleExecution tests the MUSE plugin through LifecycleExecutor.
func TestMusePluginLifecycleExecution(t *testing.T) {
	// Create a temporary town with a mock MUSE-like plugin
	townRoot := t.TempDir()

	// Create plugins directory
	pluginDir := filepath.Join(townRoot, "plugins", "muse-mock")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatalf("failed to create plugin dir: %v", err)
	}

	// Write MUSE-like plugin.md
	pluginMD := `+++
name = "muse-mock"
description = "Mock MUSE plugin for testing"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
tribe_cli = "echo"
timeout_ms = 2000
max_results = 3
include_kb = true

[tracking]
labels = ["plugin:muse-mock", "category:knowledge", "lifecycle:on_spawn"]
digest = false
+++

# MUSE Mock

Mock implementation for testing lifecycle execution.
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	// Write mock hook script that outputs context
	hookScript := `#!/bin/sh
echo "## Tribal Knowledge (from MUSE Mock)"
echo ""
echo "### Config Values Received"
echo "- TRIBE_CLI: $GT_CONFIG_TRIBE_CLI"
echo "- MAX_RESULTS: $GT_CONFIG_MAX_RESULTS"
echo "- INCLUDE_KB: $GT_CONFIG_INCLUDE_KB"
echo "- TIMEOUT_MS: $GT_CONFIG_TIMEOUT_MS"
echo ""
echo "### Environment"
echo "- HOOK_BEAD: ${HOOK_BEAD:-not set}"
echo "- RIG: ${RIG:-not set}"
echo "- POLECAT: ${POLECAT:-not set}"
echo ""
echo "---"
echo "*Context provided by MUSE mock*"
`
	hookPath := filepath.Join(pluginDir, "hook.sh")
	if err := os.WriteFile(hookPath, []byte(hookScript), 0755); err != nil {
		t.Fatalf("failed to write hook.sh: %v", err)
	}

	// Create executor and run
	executor := NewLifecycleExecutor(townRoot, nil)

	env := map[string]string{
		"HOOK_BEAD": "gt-test123",
		"RIG":       "gastown",
		"POLECAT":   "Toast",
	}

	context, results := executor.ExecuteForEvent(EventOnSpawn, env)

	// Verify results
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	result := results[0]
	if result.Error != nil {
		t.Errorf("unexpected error: %v", result.Error)
	}

	if result.PluginName != "muse-mock" {
		t.Errorf("expected plugin name 'muse-mock', got %q", result.PluginName)
	}

	// Verify context contains expected output
	if context == "" {
		t.Fatal("expected non-empty context")
	}

	expectedStrings := []string{
		"Tribal Knowledge (from MUSE Mock)",
		"TRIBE_CLI: echo",
		"MAX_RESULTS: 3",
		"INCLUDE_KB: true",
		"HOOK_BEAD: gt-test123",
		"RIG: gastown",
		"POLECAT: Toast",
	}

	for _, expected := range expectedStrings {
		if !contains(context, expected) {
			t.Errorf("context missing expected string %q\nContext:\n%s", expected, context)
		}
	}
}

// TestMusePluginConfigEnvVars verifies config values are properly passed as env vars.
func TestMusePluginConfigEnvVars(t *testing.T) {
	townRoot := t.TempDir()
	pluginDir := filepath.Join(townRoot, "plugins", "config-test")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatalf("failed to create plugin dir: %v", err)
	}

	// Plugin with various config types
	pluginMD := `+++
name = "config-test"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
string_val = "hello"
int_val = 42
bool_val = true
float_val = 3.14
+++

Test
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	// Hook that prints all GT_CONFIG_ env vars
	hookScript := `#!/bin/sh
env | grep GT_CONFIG_ | sort
`
	if err := os.WriteFile(filepath.Join(pluginDir, "hook.sh"), []byte(hookScript), 0755); err != nil {
		t.Fatalf("failed to write hook.sh: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)
	context, results := executor.ExecuteForEvent(EventOnSpawn, nil)

	if len(results) != 1 || results[0].Error != nil {
		t.Fatalf("plugin execution failed: %v", results)
	}

	// Verify config env vars
	expectedEnvVars := []string{
		"GT_CONFIG_STRING_VAL=hello",
		"GT_CONFIG_INT_VAL=42",
		"GT_CONFIG_BOOL_VAL=true",
	}

	for _, expected := range expectedEnvVars {
		if !contains(context, expected) {
			t.Errorf("missing env var %q in output:\n%s", expected, context)
		}
	}
}

// TestMuseHookScriptGracefulDegradation tests that hook fails gracefully.
func TestMuseHookScriptGracefulDegradation(t *testing.T) {
	townRoot := t.TempDir()
	pluginDir := filepath.Join(townRoot, "plugins", "graceful")
	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		t.Fatalf("failed to create plugin dir: %v", err)
	}

	// Plugin that mimics MUSE's graceful degradation
	pluginMD := `+++
name = "graceful"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
tribe_cli = "nonexistent-command-xyz"
+++

Test graceful degradation
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.md"), []byte(pluginMD), 0644); err != nil {
		t.Fatalf("failed to write plugin.md: %v", err)
	}

	// Hook that checks for tribe CLI and exits gracefully if not found
	hookScript := `#!/bin/sh
TRIBE_CLI="${GT_CONFIG_TRIBE_CLI:-tribe}"

if ! command -v "$TRIBE_CLI" >/dev/null 2>&1; then
    echo "Warning: CLI not found" >&2
    exit 0  # Graceful exit
fi

echo "CLI found"
`
	if err := os.WriteFile(filepath.Join(pluginDir, "hook.sh"), []byte(hookScript), 0755); err != nil {
		t.Fatalf("failed to write hook.sh: %v", err)
	}

	executor := NewLifecycleExecutor(townRoot, nil)
	_, results := executor.ExecuteForEvent(EventOnSpawn, nil)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	// Should succeed (exit 0) even though CLI doesn't exist
	if results[0].Error != nil {
		t.Errorf("expected graceful success, got error: %v", results[0].Error)
	}
}
