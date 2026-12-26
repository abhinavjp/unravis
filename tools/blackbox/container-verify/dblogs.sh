#!/usr/bin/env bash
# Counts the logs of disposable Redis 7, MongoDB 7 and SQL Server 2022 containers with the recorder's redisLog, mongoLog and sqlLog groups
# (container evidence only). Needs Docker and Go. Usage: tools/blackbox/container-verify/dblogs.sh
set -euo pipefail
cd "$(dirname "$0")/../../.."
node "tools/ci/docker-owner.mjs" || exit 2 # the containers get passwords: only this account's own Docker
work=$(mktemp -d)
redis=unravis-verify-redislog-$$
mongo=unravis-verify-mongolog-$$
sql=unravis-verify-sqllog-$$
sqlpw="Vr!$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')"
trap 'docker rm -f "$redis" "$mongo" "$sql" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
docker run -d --name "$redis" redis:7 --enable-protected-configs yes >/dev/null
docker run -d --name "$mongo" mongo:7 --slowms 0 >/dev/null
for _ in $(seq 1 60); do docker exec "$redis" redis-cli ping >/dev/null 2>&1 && break; sleep 1; done
for _ in $(seq 1 60); do docker exec "$mongo" mongosh --quiet --eval 'db.runCommand({ping:1})' >/dev/null 2>&1 && break; sleep 2; done
# A save into a folder that cannot be written makes Redis log a real failed save.
docker exec "$redis" redis-cli config set dir /proc >/dev/null
docker exec "$redis" redis-cli bgsave >/dev/null
docker exec "$mongo" mongosh --quiet --eval 'db.getSiblingDB("verify").c.insertMany([{a:1},{a:2}]); db.getSiblingDB("verify").c.find({a:1}).toArray()' >/dev/null
sleep 3
docker logs "$redis" >"$work/redis.log" 2>&1
docker logs "$mongo" >"$work/mongo.log" 2>&1
for pair in "redisLog:$work/redis.log" "mongoLog:$work/mongo.log"; do
  # Only the newest lines: one recorder round reads at most 256 KiB.
  tail -n 200 "${pair#*:}" | tail -c 200000 >"${pair#*:}.tail"
  UNRAVIS_VERIFY_DBLOG="${pair#*:}.tail" UNRAVIS_VERIFY_DBLOG_KIND="${pair%%:*}" \
    go test -count=1 -v -run '^TestContainerDBLogRecording$' ./internal/blackbox | grep -E 'dblog |^---|FAIL'
done

# The SQL Server ERRORLOG, with a few refused sign-ins in it.
docker run -d --name "$sql" -e ACCEPT_EULA=Y -e MSSQL_SA_PASSWORD="$sqlpw" mcr.microsoft.com/mssql/server:2022-latest >/dev/null
for _ in $(seq 1 60); do docker logs "$sql" 2>&1 | grep -q 'ready for client connections' && break; sleep 2; done
sleep 10
for _ in 1 2 3; do docker exec "$sql" /opt/mssql-tools18/bin/sqlcmd -C -S localhost -U sa -P wrong-on-purpose -Q 'select 1' >/dev/null 2>&1 || true; done
sleep 3
docker cp "$sql":/var/opt/mssql/log/errorlog "$work/errorlog"
UNRAVIS_VERIFY_SQLLOG="$work/errorlog" go test -count=1 -v -run '^TestContainerSQLLogRecording$' ./internal/blackbox | grep -E 'sqllog|^---|FAIL'
