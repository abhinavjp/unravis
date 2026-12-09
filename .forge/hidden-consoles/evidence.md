# Evidence: hidden consoles
- Before: Windows Terminal window became VISIBLE at each watchdog tick (13:50:06 pwsh.exe) and every 5 min for Homestretch-AutoRedeploy (13:48:46, 13:53:46, 13:58:46 powershell.exe).
- After converting the live tasks (14:11): no VISIBLE console/terminal window from 14:12 to 14:20 (window watcher, EnumWindows every 150 ms); the 14:18:46 AutoRedeploy run created only hidden node consoles.
- Tests: tasklog 8 groups ok, Test-HiddenTask all checks passed, check-hidden-windows exit 0 (214 files), Test-Housekeeping all passed, test-watchdog ok, go build/vet ok, winhide tests ok, hsaction/cicli/hscli tests ok.

## prepush substitute (honest note)
tools/ci/prepush.sh was NOT run locally (PC busy). Substitute: GitHub fast-build and all 30 required/informational GitHub checks green on PR 797 at 875e7e5e (merged as 450bff06); local/fast-build was still queued on the local agent at merge time.
