# Job concurrency and slot handover

When a PR triggers many `outrunner` jobs, up to `max_runners` (4) of them start at about the same time. Each time one finishes, the next queued job starts within about 10s. A finished runner must never hold a slot while jobs wait.

## Sub-features

- `conc-burst`: the first 4 queued jobs start within a few seconds of each other.
- `conc-handover`: each later job starts at most 10s after a slot is freed.
- `conc-cap`: no more than 4 runner containers are alive at once.
- `conc-no-leak`: no container or registered runner remains after the run.

## How to get to it (user POV)

- Open or push to a PR on `SpaceVision-ai/space-vision-platform`. The CI workflow queues 7 `outrunner` jobs.
- Re-run an existing run (`gh run rerun <id>`). This needs the user's OK, because it adds CI history to the PR.

## Driving it with job-timeline / Mac Studio log

Preconditions:

- The doctor passes, and `--version` shows the build under test.
- The run under test started **after** the build was deployed. Check its `createdAt` against the time of the `Listening for jobs` line.

- **Pick the run.** Run `gh run list -R SpaceVision-ai/space-vision-platform -L 15 --json databaseId,event,createdAt,conclusion,headBranch,displayTitle | jq -r '.[] | [.databaseId,.event,.createdAt,.conclusion,.headBranch,.displayTitle] | @tsv'`. Use a `pull_request` run with 7 `outrunner` jobs.
- **Measure.** Run `scripts/job-timeline.sh <run-id> | tee ~/outrunner-verify/<dir>/timeline-<run-id>.txt`. All of these must hold:
  - `peak concurrency: 4`
  - `first 4 starts spread:` ≤ 5s
  - every `handovers:` value ≤ 10s
- **Correlate.** The user runs this on the Mac Studio, with the run's window in UTC: `grep -E 'Spawning runner|Runner provisioned|Job started|Job completed|Desired runner count' /opt/homebrew/var/log/outrunner.log | awk '$2>="HH:MM:SS" && $2<="HH:MM:SS"'`. Expect these lines:
  - `Desired runner count requested=7 … current=0` near the start.
  - Within a few seconds of each `Job completed`, a `Spawning runner`.
  - `current` never above 4.
- **Cap and leak.** The user runs `docker ps -a --filter name=macstudio-outrunner- --format '{{.Names}} {{.Status}}'` after the run. Expect an empty output, or only containers of a newer run. Then run `gh api repos/SpaceVision-ai/space-vision-platform/actions/runners --jq '.runners[] | select(.name|startswith("macstudio-outrunner-")) | [.name,.status,.busy] | @tsv'`. No `offline` entries should remain.
- **Proof.** Save the timeline, the log excerpt and both listings. `NOTES.md` states the build, the run ID, and pass or fail against the three thresholds.

## Gotchas

- A handover only means an idle slot if the next job was already queued. Compare it with that job's `queue_wait`. Jobs gated by `needs:` start late on purpose.
- About 7–9s of each handover is container start plus runner registration. A value of 8s is healthy, not a regression.
- Before the fix, gaps of 58s–138s appeared. Run `47662508033` shows a 138s handover, so use it as the known-bad reference.
- Times are UTC in both the API and the log. The Mac Studio terminal shows local time (KST) unless you use the log.
- `Desired runner count` lines exist only at `--log-level debug`.
