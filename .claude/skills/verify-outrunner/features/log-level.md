# Log level

`--log-level` (debug, info, warn or error; case-insensitive; default info) sets outrunner's log level. The scaleset listener logs at WARN unless the level is debug. Debug adds `Desired runner count` lines with `requested`, `target` and `current`.

## Sub-features

- `ll-parse`: the accepted values work, and anything else fails with `invalid log level`.
- `ll-debug`: at debug, `Desired runner count` lines appear in the log.
- `ll-default`: without the flag, no DEBUG lines appear.

## How to get to it (user POV)

- `outrunner --log-level debug …` on the command line.
- The `ProgramArguments` in the launchd plist on the Mac Studio.

## Driving it with local-smoke / Mac Studio log

Preconditions:

- `go` is available locally. For `ll-debug`, the Mac Studio plist passes `--log-level debug`.

- **Parse (local).** Run `scripts/local-smoke.sh`. Cases `bad-log-level` (`invalid log level "loud"`) and `log-level-case` (`DEBUG` accepted) must PASS. `help` must list `--log-level`.
- **Debug output (Mac Studio).** The user runs `grep -c 'Desired runner count' /opt/homebrew/var/log/outrunner.log; grep 'Desired runner count' /opt/homebrew/var/log/outrunner.log | tail -3`. **Pass:** a non-zero count, and lines carrying `requested=`, `target=` and `current=`.
- **Proof.** Save `cases/bad-log-level.txt`, `cases/log-level-case.txt` and the grep output.

## Gotchas

- Debug output includes a listener poll line about every 50s per scale set, so the log grows fast. Drop the flag from the plist once diagnosis is over.
- `ll-default` on the Mac Studio means editing the plist and restarting. Do it only when the user plans that change anyway.
