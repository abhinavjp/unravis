# Board journey evidence

Revision: `a3e64772b1edf390d7af8720847fd61a16b09c2f` (with uncommitted board/test changes). Fixture observations and isolated action store unless stated otherwise.

| Journey | State | Viewport | Revision | Result | Screenshots |
|---|---|---|---|---|---|
| J1 | first look and sources | 1440x900 | a3e64772b1ed | pass | [j1-overview.png](j1-overview.png), [j1-evidence.png](j1-evidence.png) |
| J2 | needs you and answer | 1440x900 | a3e64772b1ed | pass | [j2-desk.png](j2-desk.png), [j2-answer-link.png](j2-answer-link.png) |
| J3 | stuck item to reason | 1440x900 | a3e64772b1ed | pass | [j3-stuck.png](j3-stuck.png), [j3-reason.png](j3-reason.png) |
| J4 | failed check and ask Claude | 1440x900 | a3e64772b1ed | pass | [j4-check.png](j4-check.png), [j4-preview.png](j4-preview.png), [j4-queued.png](j4-queued.png) |
| J5 | tell the factory | 1440x900 | a3e64772b1ed | pass | [j5-compose.png](j5-compose.png), [j5-recorded.png](j5-recorded.png) |
| J6 | efficiency and targets | 1440x900 | a3e64772b1ed | pass | [j6-speed.png](j6-speed.png), [j6-efficiency.png](j6-efficiency.png) |
| J7 | hub down and what to do | 1440x900 | a3e64772b1ed | pass | [j7-overview.png](j7-overview.png), [j7-health.png](j7-health.png) |
| J8 | delegated job outcome | 1440x900 | a3e64772b1ed | pass | [j8-overview.png](j8-overview.png), [j8-jobs.png](j8-jobs.png) |
| J9 | approve exact build and evidence | 1440x900 | a3e64772b1ed | pass | [j9-desk.png](j9-desk.png), [j9-approval.png](j9-approval.png), [j9-recorded.png](j9-recorded.png) |
| J9 | opens recorded review evidence without a GitHub remote | 1440x900 | a3e64772b1ed | pass | [j9-review-evidence.png](j9-review-evidence.png), [j9-review-document.png](j9-review-document.png) |
| J10 | decision page and earlier answer | 1440x900 | a3e64772b1ed | pass | [j10-round.png](j10-round.png), [j10-decision.png](j10-decision.png), [j10-answered.png](j10-answered.png) |
| J11 | job to work item | 1440x900 | a3e64772b1ed | pass | [j11-jobs.png](j11-jobs.png), [j11-link.png](j11-link.png) |
| J12 | conductor stale and recovery | 1440x900 | a3e64772b1ed | pass | [j12-overview.png](j12-overview.png), [j12-recovery.png](j12-recovery.png) |
| empty | desk with no pending work | 1440x900 | a3e64772b1ed | pass | [empty-desk.png](empty-desk.png), [empty-health.png](empty-health.png) |
| state-usage | health finding | 1440x900 | a3e64772b1ed | pass | [state-usage-overview.png](state-usage-overview.png), [state-usage-health.png](state-usage-health.png) |
| state-watchdog | health finding | 1440x900 | a3e64772b1ed | pass | [state-watchdog-overview.png](state-watchdog-overview.png), [state-watchdog-health.png](state-watchdog-health.png) |
| state-cloud | health finding | 1440x900 | a3e64772b1ed | pass | [state-cloud-overview.png](state-cloud-overview.png), [state-cloud-health.png](state-cloud-health.png) |
| state-recovery | health finding | 1440x900 | a3e64772b1ed | pass | [state-recovery-overview.png](state-recovery-overview.png), [state-recovery-health.png](state-recovery-health.png) |
| state-advisory | health finding | 1440x900 | a3e64772b1ed | pass | [state-advisory-overview.png](state-advisory-overview.png), [state-advisory-health.png](state-advisory-health.png) |
| state-healthy | idle | 1440x900 | a3e64772b1ed | pass | [state-healthy-overview.png](state-healthy-overview.png), [state-healthy-health.png](state-healthy-health.png) |
| state-loading | waits without numbers or actions | 1440x900 | a3e64772b1ed | pass | [state-loading-loading.png](state-loading-loading.png), [state-loading-loaded.png](state-loading-loaded.png) |
| state-disconnected | refuses actions | 1440x900 | a3e64772b1ed | pass | [state-disconnected-disconnected.png](state-disconnected-disconnected.png) |
| state-connection-lost | disables stale actions | 1440x900 | a3e64772b1ed | pass | [state-connection-lost-connected.png](state-connection-lost-connected.png), [state-connection-lost-disconnected.png](state-connection-lost-disconnected.png) |
| state-connection-lost | on approval disables confirmation | 1440x900 | a3e64772b1ed | pass | [state-connection-lost-approval.png](state-connection-lost-approval.png) |
| unknown | values never become numbers | 1440x900 | a3e64772b1ed | pass | [unknown-overview.png](unknown-overview.png), [unknown-efficiency.png](unknown-efficiency.png) |
| paused | approval refusal | 1440x900 | a3e64772b1ed | pass | [paused-approval.png](paused-approval.png), [paused-refused.png](paused-refused.png) |
| below-level | approval refusal | 1440x900 | a3e64772b1ed | pass | [below-level-approval.png](below-level-approval.png), [below-level-refused.png](below-level-refused.png) |
| double-click | sends one request | 1440x900 | a3e64772b1ed | pass | [double-click-ready.png](double-click-ready.png), [double-click-recorded.png](double-click-recorded.png) |
| stale-tab | warns and does not replay | 1440x900 | a3e64772b1ed | pass | [stale-tab-before.png](stale-tab-before.png), [stale-tab-warning.png](stale-tab-warning.png) |
| reload-mid-approval | does not approve | 1440x900 | a3e64772b1ed | pass | [reload-mid-approval-typed.png](reload-mid-approval-typed.png), [reload-mid-approval-reloaded.png](reload-mid-approval-reloaded.png) |
| bad-URL | is explained | 1440x900 | a3e64772b1ed | pass | [bad-url-bad-page.png](bad-url-bad-page.png), [bad-url-bad-encoding.png](bad-url-bad-encoding.png) |
| narrow-light | viewport and controls | 390x844 | a3e64772b1ed | pass | [narrow-light-overview.png](narrow-light-overview.png), [narrow-light-composer.png](narrow-light-composer.png) |
| narrow-dark | viewport and controls | 390x844 | a3e64772b1ed | pass | [narrow-dark-overview.png](narrow-dark-overview.png), [narrow-dark-composer.png](narrow-dark-composer.png) |
| keyboard-only | and mouse reach every visible control | 1440x900 | a3e64772b1ed | pass | [keyboard-only-overview.png](keyboard-only-overview.png), [keyboard-only-health.png](keyboard-only-health.png) |
| keyboard-dialog | and panel controls | 1440x900 | a3e64772b1ed | pass | [keyboard-dialog-composer.png](keyboard-dialog-composer.png), [keyboard-dialog-panel.png](keyboard-dialog-panel.png), [keyboard-dialog-run-confirmation.png](keyboard-dialog-run-confirmation.png) |
| ask-below-level | is refused without queuing | 1440x900 | a3e64772b1ed | pass | [ask-below-level-panel.png](ask-below-level-panel.png), [ask-below-level-refused.png](ask-below-level-refused.png) |
| real-collector | CLI smoke | 1440x900 | a3e64772b1ed | pass |  |

Run time: 24.2 s.
