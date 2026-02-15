#!/bin/bash
# Outputs a "ready" pattern after a brief delay.
# Usage: log_pattern.sh [message] [delay_seconds]
MSG="${1:-server ready}"
DELAY="${2:-0.1}"
sleep "$DELAY"
echo "$MSG"
# Keep running so we don't exit immediately
sleep 60
