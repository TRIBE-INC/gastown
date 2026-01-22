+++
name = "muse"
description = "TRIBE librarian for tribal knowledge retrieval and context injection"
version = 1

[gate]
type = "event"
on = "on_spawn"

[config]
# Path to tribe CLI (defaults to "tribe" in PATH)
tribe_cli = "tribe"

# Timeout for TRIBE queries in milliseconds
timeout_ms = 5000

# Maximum number of search results to include
max_results = 5

# Include knowledge base patterns in context
include_kb = true

# Project filter for search (uses RIG name if empty)
project_filter = ""

[tracking]
labels = ["plugin:muse", "category:knowledge", "lifecycle:on_spawn"]
digest = false
+++

# MUSE - Tribal Knowledge Injection

MUSE (Multi-agent Unified System for Execution) provides tribal knowledge from past TRIBE sessions to help polecats work more effectively.

## What MUSE Does

When a polecat spawns, MUSE:

1. Extracts keywords from the hooked bead (task title and description)
2. Queries TRIBE for relevant past sessions using `tribe search`
3. Optionally queries the knowledge base for established patterns
4. Formats results as context for injection into the polecat's session

## Environment Variables

The hook receives:
- `HOOK_BEAD` - The bead ID assigned to this polecat
- `RIG` - The rig name (e.g., "gastown")
- `POLECAT` - The polecat name (e.g., "Toast")
- `WORKTREE_PATH` - Path to the polecat's worktree

## Configuration

Via `[config]` section:
- `tribe_cli` - Path to tribe CLI (default: "tribe")
- `timeout_ms` - Query timeout in ms (default: 5000)
- `max_results` - Max search results (default: 5)
- `include_kb` - Include knowledge base patterns (default: true)
- `project_filter` - Filter by project (default: uses RIG)

## Output Format

MUSE outputs markdown context that gets injected into the polecat's initial prompt:

```markdown
## Tribal Knowledge (from MUSE)

### Related Past Sessions
- **session-abc** (2d ago): Implemented similar auth flow
  Key insight: Used JWT refresh token pattern

### Relevant Patterns
- Error handling follows Result<T, E> pattern
- Tests expected in __tests__/ directories
```

## Graceful Degradation

If TRIBE is unavailable or times out:
- Hook exits with code 0 (success)
- Empty output returned (no context injection)
- Warning logged to stderr
- Polecat spawn continues normally

## Requirements

- `tribe` CLI installed and authenticated
- Network access to TRIBE services
- TRIBE account with shared session access
