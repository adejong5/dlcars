#!/bin/sh
# Duotronic LCARS plugin hook (PostToolUse on Write/Edit/MultiEdit). Passes the event
# on stdin to "dlcars check -hook", which checks the file written if it is a
# site file: problems block (Claude fixes them), entity warnings come back as
# context, anything else is silent. Without the dlcars command (on PATH, or
# a clone of the repository with Go) it does nothing.
cd "${CLAUDE_PROJECT_DIR:-.}" || exit 0
if command -v dlcars >/dev/null 2>&1; then
  exec dlcars check -hook
fi
if [ -f cmd/dlcars/main.go ] && command -v go >/dev/null 2>&1; then
  exec go run ./cmd/dlcars check -hook
fi
exit 0
