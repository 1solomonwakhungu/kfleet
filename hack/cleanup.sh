#!/usr/bin/env bash
set -euo pipefail
CLUSTERS=${KFLEET_CLUSTERS:-3}
PF_PID_FILE="/tmp/kfleet-pf.pid"
COOKIE_FILE="/tmp/kfleet-quickstart-cookie.txt"

echo "Cleaning up kfleet..."
if [ -f "$PF_PID_FILE" ]; then
    kill "$(cat "$PF_PID_FILE")" 2>/dev/null || true
    rm -f "$PF_PID_FILE"
    echo "Port-forward stopped."
fi
rm -f "$COOKIE_FILE"
for i in $(seq 1 "$CLUSTERS"); do
    kind delete cluster --name "kfleet-$i"
done
echo "Cleanup complete."
