#!/usr/bin/env bash
# Records the MongoDB groups from a disposable MongoDB 7 container and reads the recording back with the CLI (container evidence only).
# Fails unless every sample after the first has a slow-operation count above zero while the load runs (BL-1310).
# Needs Docker and Go. UNRAVIS_VERIFY_PREFIX names the container. Usage: tools/blackbox/container-verify/mongo.sh [report.json]
set -euo pipefail
cd "$(dirname "$0")/../../.."
node "tools/ci/docker-owner.mjs" || exit 2 # the containers get passwords: only this account's own Docker
report=$(realpath -m "${1:-blackbox-mongo-container.json}")
work=$(mktemp -d)
name=${UNRAVIS_VERIFY_PREFIX:-unravis-verify-}mongo-$$
rootpw=$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')
pw=$(head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n')
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
docker run -d --name "$name" -e MONGO_INITDB_ROOT_USERNAME=root -e MONGO_INITDB_ROOT_PASSWORD="$rootpw" -p 127.0.0.1::27017 mongo:7 >/dev/null
port=$(docker port "$name" 27017/tcp | head -n1 | sed 's/.*://')
sh_() { docker exec "$name" mongosh --quiet -u root -p "$rootpw" --authenticationDatabase admin --eval "$1"; }
for _ in $(seq 1 60); do sh_ 'db.runCommand({ping:1})' >/dev/null 2>&1 && break; sleep 2; done
UNRAVIS_LIVE_VERIFY_MONGO_SCRIPT="$work/acl.js" go test -count=1 -run '^TestLiveVerifyMongoRecording$' ./internal/blackbox >/dev/null
# The script's mongosh lines, with the administrator's prompt answered and "use admin" spelled for --eval.
acl=$(sed -n "/^use admin$/,/^To take them away/p" "$work/acl.js" | sed -e '1s/.*/db = db.getSiblingDB("admin")/' -e '/^To take/d' -e "s/passwordPrompt()/\"$pw\"/")
sh_ "$acl" >/dev/null
user=$(printf '%s' "$acl" | grep -o 'createUser({user: "[^"]*"' | head -n1 | cut -d'"' -f2)
# Load: inserts, scans and profiled slow operations for the whole recording.
sh_ "const d=db.getSiblingDB('verify'); d.setProfilingLevel(1,{slowms:1}); const end=Date.now()+70000; let i=0; while(Date.now()<end){d.c.insertMany(Array.from({length:500},()=>({a:++i,b:'x'.repeat(200)}))); d.c.find({b:/y/}).toArray(); d.c.aggregate([{\$sort:{b:1,a:-1}},{\$limit:5}]).toArray(); if(i>60000)d.c.drop(),i=0;}" >/dev/null 2>&1 &
load=$!
UNRAVIS_LIVE_VERIFY_MONGO_PORT=$port UNRAVIS_LIVE_VERIFY_MONGO_USER=$user UNRAVIS_LIVE_VERIFY_MONGO_PASSWORD=$pw UNRAVIS_LIVE_VERIFY_OUT="$work/rec" \
  go test -count=1 -v -run '^TestLiveVerifyMongoRecording$' ./internal/blackbox | grep -E 'liveverify|^---|FAIL'
kill "$load" 2>/dev/null || true
for g in mongo mongoOps; do
  go run ./cmd/unravis blackbox inspect --offline --input "$work/rec" --summary --group "$g" --json >"$work/$g.json"
  go run ./cmd/unravis blackbox inspect --offline --input "$work/rec" --samples 8 --group "$g" --json >"$work/$g-samples.json"
done
node -e '
const fs=require("fs"),w=process.argv[1],out={method:"container: MongoDB 7, recorder mongo groups and store run in a test, listener-trust check bypassed, not the Windows service",at:new Date().toISOString(),groups:{}};
for(const g of ["mongo","mongoOps"]){const s=JSON.parse(fs.readFileSync(`${w}/${g}.json`)).data.samples.summary??[];const f=JSON.parse(fs.readFileSync(`${w}/${g}-samples.json`)).data.samples.first??[];
out.groups[g]={figures:s.map(x=>x.name),states:[...new Set(f.map(x=>x[g]?.state))],skipped:[...new Set(f.map(x=>x[g]?.skipped).filter(Boolean))],last:f.at(-1)?.[g]};
if(g==="mongoOps")out.groups[g].slowCounts=f.map(x=>x[g]?.slowCount??null)}
fs.writeFileSync(process.argv[2],JSON.stringify(out,null,1));
for(const [g,v] of Object.entries(out.groups)) if(!v.figures.length||v.states.join()!=="ok"||v.skipped.length){console.error(g+": not ok "+JSON.stringify(v.states));process.exit(1)}
const slow=out.groups.mongoOps.slowCounts; console.log("slow counts per sample: "+JSON.stringify(slow));
if(slow.length<2||!slow.slice(1).every(n=>n>0)){console.error("mongoOps: a sample under load has no slow count");process.exit(1)}' "$work" "$report"
echo "report: $report"
