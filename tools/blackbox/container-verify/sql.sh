#!/usr/bin/env bash
# Runs the recorder's SQL runner against a disposable SQL Server 2022 container and reads the recording back (container evidence only).
# Needs Docker and Go. Usage: tools/blackbox/container-verify/sql.sh [report.json] [duration]
set -euo pipefail
cd "$(dirname "$0")/../../.."
report=$(realpath -m "${1:-blackbox-sql-container.json}")
duration=${2:-7m}
work=$(mktemp -d)
name=unravis-verify-sql-$$
password="Vr!$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

docker run -d --name "$name" -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD="$password" -e MSSQL_AGENT_ENABLED=true -e MSSQL_ENABLE_HADR=1 \
  -p 127.0.0.1::1433 mcr.microsoft.com/mssql/server:2022-latest >/dev/null
port=$(docker port "$name" 1433/tcp | head -n1 | sed 's/.*://')
for _ in $(seq 1 60); do
  docker logs "$name" 2>&1 | grep -q 'ready for client connections' && break
  sleep 2
done
sleep 10

# The real recorder writes the folder and its manifest. Its host sampler is Windows only, so it stops at once; that is expected here.
printf '{"name":"verify","folder":"%s/rec","intervalSeconds":15,"keepDays":2,"maxGB":1,"minFreePercent":1,"port":18999,"bind":"127.0.0.1","record":{},"logPaths":[],"probe":{}}\n' "$work" >"$work/blackbox.json"
printf 'a%.0s' $(seq 1 64) | sha256sum | cut -d' ' -f1 >"$work/readkey.sha256"
go run ./cmd/unravis-blackbox run --config "$work/blackbox.json" --key-file "$work/readkey.sha256" >/dev/null 2>&1 || true

UNRAVIS_VERIFY_SQL_PORT=$port UNRAVIS_VERIFY_SQL_SA_PASSWORD=$password UNRAVIS_VERIFY_FOLDER="$work/rec" UNRAVIS_VERIFY_OUT="$report" \
  UNRAVIS_VERIFY_DURATION=$duration go test -count=1 -timeout 40m -run '^TestContainerSQLRecording$' ./internal/server
echo "report: $report"
