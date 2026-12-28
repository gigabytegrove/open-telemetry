#!/usr/bin/env bash
set -Eeuo pipefail

echo "Open Telemetry uses source-only distribution." >&2
echo "Registry publication and GitHub releases are disabled." >&2
echo "Build and qualify locally before running deploy/install.sh." >&2

exit 1
