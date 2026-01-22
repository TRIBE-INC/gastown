#!/bin/bash
# MUSE Tribal Knowledge Hook
# Called on polecat spawn to inject relevant context from TRIBE sessions

set -euo pipefail

# Configuration from plugin (passed as GT_CONFIG_* env vars)
TRIBE_CLI="${GT_CONFIG_TRIBE_CLI:-tribe}"
MAX_RESULTS="${GT_CONFIG_MAX_RESULTS:-5}"
INCLUDE_KB="${GT_CONFIG_INCLUDE_KB:-true}"
PROJECT="${GT_CONFIG_PROJECT_FILTER:-$RIG}"

# Check if tribe CLI is available
if ! command -v "$TRIBE_CLI" &>/dev/null; then
    echo "Warning: tribe CLI not found at '$TRIBE_CLI'" >&2
    exit 0  # Graceful degradation
fi

# Get bead details if HOOK_BEAD is set
KEYWORDS=""
if [[ -n "${HOOK_BEAD:-}" ]]; then
    # Try to extract title and description from bead
    if command -v bd &>/dev/null; then
        BEAD_INFO=$(bd show "$HOOK_BEAD" --json 2>/dev/null || echo "{}")
        TITLE=$(echo "$BEAD_INFO" | jq -r '.title // empty' 2>/dev/null || echo "")
        DESC=$(echo "$BEAD_INFO" | jq -r '.description // empty' 2>/dev/null || echo "")
        KEYWORDS="$TITLE $DESC"
    fi
fi

# If no keywords from bead, use rig name as fallback
if [[ -z "$KEYWORDS" ]]; then
    KEYWORDS="$RIG"
fi

# Clean up keywords (remove special chars, limit length)
KEYWORDS=$(echo "$KEYWORDS" | tr -cd '[:alnum:][:space:]-_' | head -c 200)

# Skip if no meaningful keywords
if [[ -z "$KEYWORDS" || "$KEYWORDS" =~ ^[[:space:]]*$ ]]; then
    exit 0
fi

# Query TRIBE for relevant sessions
SESSIONS=""
if SESSIONS=$("$TRIBE_CLI" search "$KEYWORDS" --project="$PROJECT" --limit="$MAX_RESULTS" --format=markdown 2>/dev/null); then
    :  # Success
else
    # tribe search failed - graceful degradation
    echo "Warning: tribe search failed" >&2
    SESSIONS=""
fi

# Query knowledge base if enabled
KB_PATTERNS=""
if [[ "$INCLUDE_KB" == "true" ]]; then
    if KB_PATTERNS=$("$TRIBE_CLI" kb search "$KEYWORDS" --limit=3 --format=markdown 2>/dev/null); then
        :  # Success
    else
        KB_PATTERNS=""
    fi
fi

# Output context if we have any results
if [[ -n "$SESSIONS" || -n "$KB_PATTERNS" ]]; then
    echo "## Tribal Knowledge (from MUSE)"
    echo ""

    if [[ -n "$SESSIONS" ]]; then
        echo "### Related Past Sessions"
        echo ""
        echo "$SESSIONS"
        echo ""
    fi

    if [[ -n "$KB_PATTERNS" ]]; then
        echo "### Relevant Patterns"
        echo ""
        echo "$KB_PATTERNS"
        echo ""
    fi

    echo "---"
    echo "*Context provided by MUSE tribal knowledge system*"
fi

exit 0
