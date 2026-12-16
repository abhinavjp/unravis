# Hub lanes that work (checked once, 16 Dec 2026 07:35 UTC, `hub-job.mjs lanes`)

Rule: probe once per session, do not retry a failing lane. Banned lanes (owner): battle-sonnet, master-opus, feedback-haiku.

- Used for the whole rc.89 to rc.94 stretch and still `ok`: `agy-gemini-4-hydrogen-medium` (default for code patches; no Go toolchain on the hub, run the tests locally), alternates `agy-gemini-4-neon-medium`, `agy-agy-b-gemini-4-hydrogen-medium`, `agy-agy-nirja-gemini-4-hydrogen-medium`.
- `ok` by probe: `claude-parth-kotak-sonnet`, `claude-raxit-shah-claude-sonnet-5`, `claude-raxit-shah-claude-opus-5-5` (review only), `droid-jayeshk2-glm-5-3`, `droid-jayeshk2-gpt-6-1-terra`, `droid-jayeshk2-kimi-k3-1-pro`, `droid-jayeshk2-mistral-large-4`, several gumloop, manus and pi lanes.
- `fail` by probe: `agy-claude-sonnet-5-5-medium-claude-sonnet-5-5-medium`, `claude-arpan/devopsteam/dishant/krutik/rakesh/sadab/sanketj/vaishvi-sonnet`, `commandcode-zai-org-glm-5-2`, `commandcode-deepseek-deepseek-v4-flash-fast`, the droid lanes without `jayeshk2`.
- `claude-chhaya-sonnet` probes `ok` but returned empty failed jobs twice (107508, 107509): do not use.

Every returned patch is untrusted: `git apply --check`, read the whole diff, run the tests locally.
