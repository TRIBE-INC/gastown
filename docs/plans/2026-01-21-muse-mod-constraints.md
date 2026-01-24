# MUSE MOD Integration - Constraints Document

> Design constraints and requirements for integrating TRIBE MUSE (librarian agent) into Gas Town.
> Written 2026-01-21.
> **Updated 2026-01-23: Implementation complete, P0 features shipped.**

## Implementation Status

| Component | Status | PR |
|-----------|--------|-----|
| Lifecycle plugin infrastructure | ✅ Complete | [#1](https://github.com/TRIBE-INC/gastown/pull/1) |
| MUSE plugin (on_spawn) | ✅ Complete | [#2](https://github.com/TRIBE-INC/gastown/pull/2) |
| Integration with gt prime | ✅ Complete | [#2](https://github.com/TRIBE-INC/gastown/pull/2) |
| Unit tests | ✅ 16 tests passing | [#2](https://github.com/TRIBE-INC/gastown/pull/2) |
| Documentation | ✅ Complete | plugin-system.md |

### Files Changed

**Lifecycle Plugin Infrastructure (PR #1):**
- `internal/plugin/types.go` - Added lifecycle event constants
- `internal/plugin/lifecycle.go` - LifecycleExecutor implementation
- `internal/plugin/lifecycle_test.go` - 8 unit tests
- `internal/plugin/scanner.go` - Added Config field to Plugin struct
- `docs/design/plugin-system.md` - Lifecycle events documentation

**MUSE Plugin (PR #2):**
- `plugins/muse/plugin.md` - Plugin definition with on_spawn gate
- `plugins/muse/hook.sh` - Hook script querying tribe CLI
- `internal/cmd/prime_output.go` - Integration with gt prime
- `internal/plugin/muse_integration_test.go` - 4 integration tests
- `internal/cmd/prime_test.go` - 4 executeSpawnPlugins tests

## Problem Statement

Gas Town needs access to **tribal knowledge** — shared organizational memory across all TRIBE members working in a repository. This knowledge enables:

1. **Context recovery on handoff** — New agents continue work without losing context
2. **Historical search** — "How did we solve X before?"
3. **Cross-rig knowledge sharing** — Patterns discovered in one rig benefit others
4. **Audit & debugging** — Post-mortem analysis when things go wrong
5. **Multi-user coordination** — Shared sessions across all TRIBE members

MUSE is TRIBE's librarian agent that already stores and indexes session histories. Rather than building a new system, we wrap TRIBE MUSE in a gastown-friendly agent with gastown-friendly hooks.

---

## Core Constraints

### C1: Plugin System Extension

MUSE integration MUST use the **existing Plugin system** with extended gate types.

**Rationale**: Gas Town already has a plugin system with discovery, configuration, and execution. Rather than creating a new "MOD" concept, we extend plugins to support lifecycle events.

**Current Gate Types**:
- `cooldown` — Run if enough time has passed
- `cron` — Run on schedule
- `condition` — Run if check command returns 0
- `event` — Run on events (currently only `startup`)
- `manual` — Explicit trigger only

**New Lifecycle Events** (extend `event` gate):
- `on_spawn` — Triggered before polecat starts work
- `on_handoff` — Triggered on handoff event
- `on_planning` — Triggered during convoy creation

**Acceptance Criteria**:
- MUSE is a standard plugin in `~/gt/plugins/muse/`
- Enabled/disabled via plugin config (not separate MOD config)
- Gas Town works identically when plugin disabled or TRIBE unavailable
- No runtime errors — graceful degradation

### C2: Use Existing TRIBE CLI

MUSE integration MUST use the existing `tribe` CLI commands, not build new data pipelines.

**Available Commands**:
- `tribe search "keyword"` — Locate sessions by topic
- `tribe recall <session-id>` — Retrieve specific session summaries
- `tribe kb search "topic"` — Query knowledge base by category
- `tribe sessions list` — View recent work with time filtering

**Rationale**: TRIBE CLI already handles data collection from codegen CLIs (Claude, Codex, Cursor, Gemini). No new data pipeline needed.

### C3: Bidirectional Push + Pull

The integration uses a **bidirectional** pattern:
- **Push**: Gastown triggers MUSE indexing at key lifecycle moments
- **Pull**: Gastown queries MUSE for context when needed

**Rationale**: Ensures tribal knowledge stays current and is available when needed.

### C4: Agent-Agnostic

MUSE MOD MUST work across all supported coding agents:
- Claude Code
- Codex
- Cursor
- Gemini

**Rationale**: Gas Town's `RuntimeConfig` already supports multiple providers. MUSE integration should not break this.

### C5: Key Lifecycle Moments

MUSE involvement triggers at specific gastown lifecycle moments:

| Moment | MUSE Action | Priority |
|--------|-------------|----------|
| **Polecat spawn** | Inject relevant tribal knowledge into context | P0 (must have) |
| **Mayor planning** | Provide historical patterns for convoy creation | P0 (must have) |
| **Handoff** | Capture summary, inject to successor | P1 (should have) |
| **INQUISITION** | Periodic verification workers are on track | P1 (should have) |
| **Merge queue** | Verify approach aligns with established patterns | P2 (nice to have) |

### C6: Non-Blocking Operations

MUSE queries MUST NOT block critical paths.

**Rationale**:
- Polecat spawn should not wait indefinitely for MUSE
- If MUSE is slow/unavailable, graceful degradation to no-context spawn

**Timeout Strategy**:
- Fast path: 3-5 second timeout for context injection
- Background: Async indexing without blocking
- Fallback: Proceed without tribal knowledge if timeout

---

## Architecture Constraints

### A1: Plugin Location

```
~/gt/plugins/
└── muse/
    └── plugin.md           # Plugin definition with TOML frontmatter
```

**Town-level**: MUSE is organizational knowledge, not rig-specific.

### A2: Plugin Definition Format

```markdown
+++
name = "muse"
description = "TRIBE librarian for tribal knowledge retrieval"
version = 1

[gate]
type = "event"
on = "on_spawn"              # NEW: lifecycle event type

[config]                      # NEW: plugin-specific config section
tribe_cli = "tribe"
timeout_ms = 5000
max_results = 5

[tracking]
labels = ["plugin:muse", "category:knowledge"]
digest = false               # Don't squash MUSE interactions
+++

# MUSE Tribal Knowledge Injection

## On Spawn

Query TRIBE for relevant context and inject into polecat's initial prompt.

1. Get the hooked bead details: `bd show $HOOK_BEAD --json`
2. Extract keywords from title and description
3. Query TRIBE: `tribe search "$KEYWORDS" --project=$RIG --limit=5`
4. Format results as context block
5. Return context for injection

## On Handoff

Capture session summary and store in TRIBE.

## On Planning

Provide historical patterns to Mayor for convoy creation.
```

### A3: Extended Gate Types

Add to `internal/plugin/types.go`:

```go
const (
    // Existing gates...
    GateEvent GateType = "event"

    // Event.On values (existing):
    EventStartup = "startup"

    // Event.On values (new lifecycle events):
    EventOnSpawn    = "on_spawn"     // Before polecat starts
    EventOnHandoff  = "on_handoff"   // On handoff event
    EventOnPlanning = "on_planning"  // During convoy creation
)
```

### A4: Execution Model

Unlike periodic plugins (dog dispatch), lifecycle plugins execute **inline**:

```go
// internal/plugin/lifecycle.go (new)
type LifecycleExecutor struct {
    scanner *Scanner
}

// ExecuteForEvent finds and runs plugins matching the lifecycle event.
// Returns context string to inject, or empty if no plugins or all fail.
func (e *LifecycleExecutor) ExecuteForEvent(event string, env map[string]string) (string, error) {
    plugins := e.scanner.GetPluginsForEvent(event)
    var context strings.Builder
    for _, p := range plugins {
        result, err := e.executePlugin(p, env)
        if err != nil {
            // Log warning, continue with other plugins
            continue
        }
        context.WriteString(result)
    }
    return context.String(), nil
}
```

### A5: Integration Points

**Polecat Spawn** (`internal/polecat/manager.go`):
```go
// Before starting agent session
executor := plugin.NewLifecycleExecutor(scanner)
context, _ := executor.ExecuteForEvent("on_spawn", map[string]string{
    "HOOK_BEAD": hookBeadID,
    "RIG": rigName,
    "POLECAT": polecatName,
})
// Inject context into initial prompt
```

**Handoff** (`internal/beads/handoff.go`):
```go
// After handoff bead created
executor.ExecuteForEvent("on_handoff", map[string]string{
    "HANDOFF_BEAD": handoffBeadID,
    "FROM_AGENT": fromAgent,
    "SUMMARY": summary,
})
```

**Mayor Planning** (`internal/mayor/manager.go`):
```go
// Before convoy creation
context, _ := executor.ExecuteForEvent("on_planning", map[string]string{
    "CONVOY_INTENT": intent,
    "RIG": rigName,
})
```

---

## Technical Constraints

### T1: Graceful Degradation

If MUSE/TRIBE unavailable:
- Log warning once (not per-operation)
- Skip context injection
- Continue with standard gastown behavior
- Periodic retry to re-enable

### T2: Caching Strategy

Context queries should cache to avoid redundant CLI calls:
- Cache key: `<rig>:<issue-id>:<query-hash>`
- TTL: 5 minutes (stale context better than slow startup)
- Invalidate on new session completion

### T3: Context Format

MUSE context injected as structured prompt section:

```markdown
## Tribal Knowledge (from MUSE)

### Related Past Sessions
- **session-abc123** (2 days ago): Implemented similar auth flow
  - Key insight: Used JWT refresh tokens pattern
  - Files touched: auth/*, middleware/*

### Relevant Patterns
- Error handling in this codebase follows X pattern
- Tests are expected in __tests__ directories
```

### T4: INQUISITION Protocol

MUSE can initiate **INQUISITION** — periodic check-ins:

1. MUSE queries active polecat's recent commits
2. Compares against task requirements (from hooked bead)
3. If drift detected, sends mail with clarifying questions
4. Polecat receives via existing mail system

**Trigger**: Configurable interval (default: disabled, opt-in)

---

## Non-Goals (Explicit Exclusions)

1. **Building new data storage** — Use TRIBE's existing storage
2. **Real-time streaming** — Batch queries sufficient for v1
3. **Cross-town federation** — Single town scope for v1
4. **MUSE as required dependency** — Must remain optional
5. **Modifying TRIBE CLI** — Use as-is, file issues if needed

---

## Dependencies

### External
- `tribe` CLI installed and configured
- TRIBE account with access to shared sessions
- Network access to TRIBE services

### Internal
- Gas Town plugin system (for MOD execution model)
- Beads system (for handoff context)
- Mail system (for INQUISITION messages)
- Town settings (for MOD configuration)

---

## Success Criteria

| Criterion | Status | Notes |
|-----------|--------|-------|
| Polecat context injection works | ✅ | on_spawn hook injects tribal knowledge |
| Mayor can query MUSE | ⏳ P1 | Requires on_planning implementation |
| Graceful degradation | ✅ | Tested: exit 0 when CLI unavailable |
| Toggle works | ✅ | Remove plugin directory to disable |
| No performance regression | ✅ | 5s timeout, non-blocking |

### Test Coverage

```
=== Plugin Tests (16 passing) ===
TestIsLifecycleEvent (8 subtests)
TestLifecycleExecutor_NoPlugins
TestLifecycleExecutor_NonLifecycleEvent
TestLifecycleExecutor_PluginWithHook
TestLifecycleExecutor_PluginTimeout
TestLifecycleExecutor_PluginWithoutHook
TestLifecycleExecutor_MultiplePlugins
TestLifecycleExecutor_HasPluginsForEvent

=== MUSE Integration Tests (4 passing) ===
TestMusePluginDiscovery
TestMusePluginLifecycleExecution
TestMusePluginConfigEnvVars
TestMuseHookScriptGracefulDegradation

=== Prime Integration Tests (4 passing) ===
TestExecuteSpawnPlugins/no_town_root
TestExecuteSpawnPlugins/no_plugins
TestExecuteSpawnPlugins/with_spawn_plugin
TestExecuteSpawnPlugins/plugin_failure_logged_not_fatal
```

---

## Resolved Questions

1. **MOD vs Plugin**: ✅ RESOLVED — Extended plugin system
   - Decision: Extend existing plugin system with lifecycle event gates
   - Rationale: Avoids new concept, leverages existing discovery/config
   - Implementation: `gate.type = "event"` with `gate.on = "on_spawn"`

2. **Agent vs Tool**: ✅ RESOLVED — Hooks first, agent later
   - Decision: Start with hooks for automatic injection (P0)
   - Future: Agent for explicit queries can be added as P1
   - Implementation: on_spawn hook injects context automatically

3. **Session scope**: ✅ RESOLVED — Query existing TRIBE data
   - Decision: Use TRIBE CLI's existing session index
   - Rationale: TRIBE already captures sessions from all CLIs
   - Implementation: `tribe search` and `tribe kb search` queries

## Open Questions (Remaining)

1. **on_handoff implementation**: How should handoff context be captured and sent to TRIBE?
   - Current: Only on_spawn implemented
   - Future: on_handoff would need to call `tribe` to push session summary

2. **on_planning implementation**: How should Mayor access MUSE for convoy planning?
   - Current: Not implemented
   - Future: Would inject historical patterns into Mayor's planning context

3. **INQUISITION**: Should MUSE periodically verify polecats are on track?
   - Current: Not implemented
   - Future: Could be a periodic plugin with condition gate

---

## References

- [TRIBE MUSE Documentation](https://tribecode.ai/docs/muse)
- [Gas Town Plugin System](../design/plugin-system.md)
- [Gas Town Config Types](../../internal/config/types.go)
