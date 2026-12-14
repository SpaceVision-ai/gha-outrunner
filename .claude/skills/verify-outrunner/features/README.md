# outrunner verification map

This directory is the maintained source for verifying what outrunner does for its users: CI jobs on the Mac Studio start promptly, and the service starts, logs and stops cleanly. Read the index, then follow the matching feature file. Launch, doctor, evidence and cleanup rules live in [`../SKILL.md`](../SKILL.md).

## Baseline preconditions

- The doctor in `SKILL.md` passes on both machines: one `~/outrunner-dev/outrunner` process, the expected `--version`, no 409 in the log, and `gh` able to read `SpaceVision-ai/space-vision-platform`.
- The Mac Studio config has scale set `macstudio-outrunner` with `max_runners` 4 and labels `[self-hosted, linux, outrunner]`.
- Mac Studio commands are run by the user. You write them out and the user pastes the output back.
- The evidence dir is `~/outrunner-verify/<UTC>-<feature-id>/`.

## Driving conventions

- Prefer runs that already happened (`gh run list`) over new reruns. A rerun needs the user's OK.
- Match the GitHub side and the log side through the runner name `macstudio-outrunner-<8 hex>`.
- Grep the log for the literal messages quoted in each recipe. Message text is the stable handle.
- Run `--log-level debug` only when a recipe needs `Desired runner count` lines. The log grows by about 28 MB in a few days at debug.

## Proof and skip reporting

- Pair the cause with the effect: a job's queue and start times from `job-timeline.sh`, plus the log lines for the same runner.
- For the CLI, record the command, its output and the exit code (`local-smoke.sh` writes these to `cases/<id>.txt`).
- Record the build (`--version` and sha256) in `NOTES.md` with every proof.
- When an entry point can't be reached (for example, no fresh 7-job run exists yet), report it as unverified with the reason. Don't substitute a different path.

## Feature entry contract

Each feature file has an H1 and a one-paragraph summary. These four H2s follow, in this order: `Sub-features`, `How to get to it (user POV)`, `Driving it with local-smoke / job-timeline / Mac Studio log`, `Gotchas`.

## Features

- [Job concurrency and slot handover](./job-concurrency.md): up to 4 jobs at once, and a freed slot is refilled within about 10s.
- [Container dies before its job](./container-death.md): a runner container that exits early must not leave its job stuck. This is issue #42, and it is currently expected to FAIL.
- [Graceful shutdown](./graceful-shutdown.md): SIGTERM from launchd closes the session and stops runners, with no 409 on restart.
- [Log level](./log-level.md): `--log-level debug|info|warn|error`, with the listener held at WARN unless debug is set.
- [Startup and config validation](./startup-config.md): bad flags and configs fail fast with a clear message.
