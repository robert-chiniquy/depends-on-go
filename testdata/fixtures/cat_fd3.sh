#!/bin/bash
# Reads from fd 3 and writes to stdout, then exits.
line=$(cat <&3)
echo "got from fd3: $line"
