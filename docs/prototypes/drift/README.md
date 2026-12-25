# Prototype drift strikes

Every screen shown to the owner that differs from its approved prototype is a strike. Record each strike in its own Markdown file with this front matter:

```yaml
---
id: D-2026-12-04-1
date: 2026-12-04
screen: blackbox-status
cause: one-cause-slug
status: open
check-added:
---
```

Open strikes block promotion and the rc slot. To close one, add a check that would have caught it, set `status: closed`, and reference its existing repository path or PR URL in `check-added`. Two strikes with the same cause require a process-fix PR, not just a patch. Old records without front matter containing `id:` are historical and do not count in the gate.

## Index

- [Recorder connection](recorder-connect.md)
- [Recorder Mongo connection](recorder-connect-mongo.md)
- [Recorder connection tour](recorder-connect-tour.md)
- [Scheduled cadence](scheduled-cadence.md)
- [Servers and Blackbox wizard](servers-and-blackbox-wizard.md)
- [Servers copy and its progress](servers-wizard-copy-progress.md)
