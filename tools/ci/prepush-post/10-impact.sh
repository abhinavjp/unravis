#!/usr/bin/env bash
# Evidence is advisory. A helper startup failure must leave the push gate running.
node tools/factory/lib/gate-impact.mjs || printf 'gate-impact: warning: helper failed; impact and regression are unknown\n' >&2
exit 0
