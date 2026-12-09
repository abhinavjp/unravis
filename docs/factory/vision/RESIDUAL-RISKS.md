# Attestation residual risks

Malware or a hostile process running as the same Windows user could read the dispatch key file or the board's per-run confirmation token. Defence in depth: restrict the key file with a user-only ACL, never put the key or its path in a job bundle or environment, and require interactive confirmation for owner approval. These controls do not isolate hostile processes running as the owner.

Consumption precedes publication, so a crash, downgrade, pause or status-write failure after consumption can leave a result without a published status. It must not be replayed; recovery needs a new request.

The request store does not record launch transport, lane or model, so attestation cannot independently compare these signed result fields with launch metadata.
