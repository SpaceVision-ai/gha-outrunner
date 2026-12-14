# Container dies before its job

If a runner container exits after it registers but before it finishes its job (crash, OOM, `docker kill`), the job must fail or get requeued, and the slot must be freed. It must not stay "in progress" until GitHub times it out. This is upstream issue #42 (plan item 2d). **The current build is expected to FAIL this journey.** Record the failure. Do not weaken the journey.

## Sub-features

- `death-idle`: a container killed while idle (no job yet) is replaced, and no job is affected.
- `death-running`: a container killed mid-job leaves that job failed or requeued within a bounded time, not stuck.
- `death-slot`: the killed runner's slot is refilled, and other queued jobs keep flowing.

## How to get to it (user POV)

- A runner container crashes on its own while a PR's CI is running.
- An operator runs `docker kill <container>` on the Mac Studio.

## Driving it with Mac Studio log / job-timeline

Preconditions:

- The doctor passes.
- A run with queued `outrunner` jobs is in progress. Start it with the user's OK, for example `gh run rerun <id>`.
- The user is at the Mac Studio terminal.

- **Find a target.** The user runs `docker ps --filter name=macstudio-outrunner- --format '{{.Names}} {{.Status}}'`. Pick one container name. Map it to its job by finding that runner name in `gh api repos/SpaceVision-ai/space-vision-platform/actions/runs/<id>/jobs --jq '.jobs[] | [.name,.runner_name,.status] | @tsv'`.
- **Kill it.** The user runs `docker kill <that exact name>` and notes the UTC time.
- **Watch the job.** Poll `gh api …/runs/<id>/jobs --jq '.jobs[] | select(.runner_name=="<name>") | [.status,.conclusion,.completed_at] | @tsv'` every minute for up to 15 minutes. **Pass:** the job reaches `completed` (failure or cancelled) or is requeued on another runner. **Fail:** it is still `in_progress` after 15 minutes.
- **Watch the slot.** The user runs `grep -E '<name>|Spawning runner|Failed' /opt/homebrew/var/log/outrunner.log | tail -20`. **Pass:** a `Spawning runner` follows the kill, and other queued jobs keep starting (`job-timeline.sh`).
- **Proof.** Save the kill time, the job's status polls, the log excerpt and the timeline. Record PASS or FAIL against each sub-feature.

## Gotchas

- A killed container removes itself, so `docker ps -a` won't show it. Use the log and the API.
- Killing during `Runner provisioned` (before `Job started`) exercises `death-idle`, not `death-running`. Check the log first.
- Only kill names you looked up in this run. Never use a pattern or `docker rm -f $(…)`.
- GitHub may take its own heartbeat timeout of several minutes to mark the job. That counts as stuck only past the 15-minute bound.
