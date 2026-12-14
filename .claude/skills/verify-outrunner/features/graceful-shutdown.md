# Graceful shutdown

When launchd stops the service (`launchctl bootout` or `kickstart -k`), it sends SIGTERM. outrunner must then stop its runners, close the message session, log `Shut down cleanly`, and exit within the plist's `ExitTimeOut` (40s). The next start must not hit a 409 from a stale session.

## Sub-features

- `term-clean`: SIGTERM leads to `All runners shut down` and then `Shut down cleanly`.
- `term-restart`: the next start reaches `Listening for jobs` with no 409.
- `term-rollback`: switching to the Homebrew plist and back works once each way.

## How to get to it (user POV)

- `launchctl kickstart -k gui/$(id -u)/com.spacevision.outrunner`, a restart.
- `launchctl bootout gui/$(id -u)/com.spacevision.outrunner`, a stop.
- A reboot or logout of the Mac Studio. This is not driven here.

## Driving it with Mac Studio log

Preconditions:

- The doctor passes. Prefer a moment when no `outrunner` job is running: `docker ps --filter name=macstudio-outrunner-` is empty.

- **Restart.** The user runs `launchctl kickstart -k gui/$(id -u)/com.spacevision.outrunner; sleep 20; grep -v DEBUG /opt/homebrew/var/log/outrunner.log | tail -12`. **Pass:**
  - `All runners shut down` and `Shut down cleanly` appear before the new `Loaded config`.
  - `Listening for jobs` appears afterward.
  - No `409` appears.
- **Rollback once (`term-rollback`).** The user runs the Homebrew-plist rollback from `SKILL.md` Cleanup, then the doctor. **Pass:** one process from the Homebrew binary path and `Listening for jobs`. Then the user restores the dev plist: `launchctl bootout gui/$(id -u)/com.spacevision.outrunner; cp ~/outrunner-dev/com.spacevision.outrunner.plist.dev ~/Library/LaunchAgents/com.spacevision.outrunner.plist && launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.spacevision.outrunner.plist`, then the doctor again.
- **Proof.** Save the log tails and both doctor outputs.

## Gotchas

- Builds older than the SIGTERM commit (`06fd67d`) die without `Shut down cleanly`. The next start may log a 409 for up to a few minutes.
- With jobs running, a shutdown waits up to 30s for runners and launchd kills at 40s. Expect `Shutdown timed out` in that case.
- `brew services restart outrunner` is not a way in. It starts a second listener.
