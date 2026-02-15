#!/bin/bash
# Binds to a TCP port and holds it open until killed.
# Usage: port_binder.sh <port>
PORT="${1:-0}"
exec python3 -c "
import socket, signal, sys
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(('127.0.0.1', $PORT))
s.listen(1)
print(f'listening on {$PORT}', flush=True)
signal.signal(signal.SIGTERM, lambda *a: sys.exit(0))
signal.pause()
"
