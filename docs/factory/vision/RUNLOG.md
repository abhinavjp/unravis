# Factory run log

## Open owner-side changes
- TSK-04.1 adoption (outside the repository): in the user-level hub-delegate skill, point the hub-job script at `tools/factory/hub/hub-job.mjs` after this packet is verified. Until then jobs without a Hub-Job trailer are `unlinked` findings, not failures.
