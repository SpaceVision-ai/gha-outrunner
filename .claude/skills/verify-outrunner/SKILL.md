---
name: verify-outrunner
description: Verify gha-outrunner (ephemeral GitHub Actions runners) end to end. Use when a change to the scaler, CLI flags, config, shutdown or the Docker provisioner must be proven on real jobs, or when checking how the Mac Studio runner behaves (concurrency, slot handover, SIGTERM, log level). Covers offline CLI checks on this machine, deploys to the Mac Studio, and job timelines read from GitHub.
---

# Verify outrunner

outrunner has no UI. A user touches it in three places:

1. **The CLI and config** (`outrunner --config … --log-level …`). This is checkable offline on this machine.
2. **The service on the Mac Studio.** It is a launchd agent, and its log is the only window into it.
3. **GitHub Actions.** Jobs labeled `outrunner` in `SpaceVision-ai/space-vision-platform` either start promptly or sit queued.

The real proof of scheduling behavior is a real workflow run. Unit tests (`go test -race ./...`) prove the scaler logic with mocks. They do not replace a run.

## Hard rules

- **Mac Studio commands are run by the user.** You write the exact command in a `bash` block and ask the user to paste the output back. Never ssh or scp yourself; the login needs their password.
- **Never touch tokens.** Do not read, print or pass a GitHub PAT. That includes `gh auth token`, `GITHUB_TOKEN`, and `token_file` contents. This is why a real `outrunner` cannot be launched on this machine: the offline smoke wipes the environment, and every case fails before any GitHub call.
- **On the Mac Studio, outrunner runs only under the launchd label `com.spacevision.outrunner`.** Never start it with `brew services`: two listeners on one scale set get HTTP 409. Never run `colima stop`, because Colima is the Docker host and runs under `brew services`.
- **Rerunning a workflow adds CI runs to a teammate's PR.** Prefer measuring runs that already happened. Rerun only with the user's OK.

## Launch

**Local (offline).** This one command builds a fresh binary stamped `verify-<sha>[-dirty]` into the evidence dir, then runs the CLI cases.

```bash
.claude/skills/verify-outrunner/scripts/local-smoke.sh            # evidence: ~/outrunner-verify/<UTC>-local/
.claude/skills/verify-outrunner/scripts/local-smoke.sh <dir>      # or pick the dir
```

The run is done when it prints `N passed, 0 failed`. There is no long-lived process.

**Mac Studio (real).** The service is already running. Deploying a build replaces the binary under launchd.

1. Build on this machine:

   ```bash
   GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=1.2.0-sv.$(git rev-parse --short HEAD)" -o dist/outrunner ./cmd/outrunner && gzip -kf dist/outrunner && shasum -a 256 dist/outrunner
   ```

2. Copy it over. The user runs this and types their password:

   ```bash
   scp dist/outrunner.gz spacevision@192.168.0.135:~/outrunner-dev/outrunner-new.gz
   ```

3. Swap the binary and restart. The user runs this on the Mac Studio. It keeps the running binary as `outrunner.prev`:

   ```bash
   cd ~/outrunner-dev && gunzip -f outrunner-new.gz && chmod +x outrunner-new && shasum -a 256 outrunner-new && cp outrunner outrunner.prev && mv outrunner-new outrunner && launchctl kickstart -k gui/$(id -u)/com.spacevision.outrunner && sleep 15 && pgrep -fl outrunner && grep -v DEBUG /opt/homebrew/var/log/outrunner.log | tail -5
   ```

The service is ready when the sha256 matches step 1 and the log tail has `Listening for jobs … maxRunners=4` after the restart. A `Scale set ready` line alone does not count: the message session comes after it.

The rest of the setup is fixed:

| Item | Value |
| --- | --- |
| plist | `~/Library/LaunchAgents/com.spacevision.outrunner.plist` |
| Arguments | `--config /opt/homebrew/etc/outrunner/config.yml --log-level debug` |
| ExitTimeOut | 40 |
| Log | `/opt/homebrew/var/log/outrunner.log` (stdout and stderr) |
| Rollback plist | `~/outrunner-dev/com.spacevision.outrunner.plist.brew` (the original Homebrew binary) |
| Scale set | `macstudio-outrunner`, `max_runners` 4 |
| Runner/container names | `macstudio-outrunner-<8 hex>` |

## Doctor

Run the doctor first whenever anything looks off. All of it is read-only.

On this machine:

```bash
gh api user -q .login                                                     # gh can read the org's runs
.claude/skills/verify-outrunner/scripts/job-timeline.sh "$(gh run list -R SpaceVision-ai/space-vision-platform -L 1 --json databaseId -q '.[0].databaseId')" | head -3
```

On the Mac Studio, the user runs:

```bash
pgrep -fl outrunner; ~/outrunner-dev/outrunner --version; brew services list | grep -E 'outrunner|colima'; docker ps --filter name=macstudio-outrunner- --format '{{.Names}} {{.Status}}'; grep -v DEBUG /opt/homebrew/var/log/outrunner.log | tail -5
```

The instance is healthy when all of these hold:

- Exactly one `~/outrunner-dev/outrunner` process is running.
- `--version` shows the build you expect.
- outrunner does **not** appear as started in `brew services`, and colima does.
- The log tail has no `409` and no repeating `Failed to start runner`.

Two processes or a 409 means a second listener. Stop and tell the user. Do not kill anything.

## Drive

Use the recipe from the matching feature file in [`features/`](features/README.md). You have two drivers:

- **`scripts/local-smoke.sh`** covers the CLI and config cases.
- **`scripts/job-timeline.sh <run-id> [repo] [label] [slots]`** reads a run's jobs through the GitHub API and prints:
  - each `outrunner` job with start and end times, queue wait and runner name
  - peak concurrency
  - the spread of the first `slots` starts
  - each *handover*: the time from the k-th job completion to the (slots+k)-th job start
  - the overall span

Find candidate runs like this:

```bash
gh run list -R SpaceVision-ai/space-vision-platform -L 15 --json databaseId,event,createdAt,conclusion,headBranch,displayTitle | jq -r '.[] | [.databaseId,.event,.createdAt,.conclusion,.headBranch,.displayTitle] | @tsv'
```

Correlate a GitHub job with the log through its runner name. On the Mac Studio, the user runs `grep <runner-name> /opt/homebrew/var/log/outrunner.log`.

## Evidence

Put each verification in `~/outrunner-verify/<UTC timestamp>-<feature-id>/` on this machine. That location is outside the repo and outside scratch, so cleanup never touches it. Save these files:

- **`timeline-<run>.txt`**: the full `job-timeline.sh` output.
- **`mac-<step>.txt`**: each Mac Studio output the user pastes, verbatim, with the command it came from on the first line.
- **`local-smoke` output**: `cases/<id>.txt` holds the command, the combined output and the exit code. `summary.txt` holds the totals.
- **`NOTES.md`**:
  - the build (`--version` plus sha256)
  - which entry points were exercised
  - the pass/fail call against the feature's end state
  - anything skipped, and why

Proof standards:

- **Drive the real path.** That means real workflow jobs routed by GitHub, and the real `launchctl` stop/start. Never call scaler methods by hand and call it proof.
- **Capture cause and effect.** Pair the GitHub-side timeline (a job queued, then started) with the Mac Studio log lines for the same runner names (`Spawning runner`, `Runner provisioned`, `Job completed`).
- **Check side effects as well as the log:**
  - No `macstudio-outrunner-*` container should outlive its job (`docker ps -a`).
  - No offline runner should be left registered in GitHub.
  - The session should close on shutdown (no 409 on the next start).

## Cleanup

**Local.** Delete only the built binary, and keep the cases and fixtures:

```bash
rm -f ~/outrunner-verify/<dir>/outrunner
```

**Mac Studio.** A verification starts nothing that needs tearing down, because containers auto-remove. Two exceptions:

- If you deployed a test build, either leave it running (when it is the intended build) or roll back. The user runs one of these:

  ```bash
  # previous binary:
  cd ~/outrunner-dev && mv outrunner.prev outrunner && launchctl kickstart -k gui/$(id -u)/com.spacevision.outrunner
  ```

  ```bash
  # original Homebrew service definition:
  launchctl bootout gui/$(id -u)/com.spacevision.outrunner; cp ~/Library/LaunchAgents/com.spacevision.outrunner.plist ~/outrunner-dev/com.spacevision.outrunner.plist.dev && cp ~/outrunner-dev/com.spacevision.outrunner.plist.brew ~/Library/LaunchAgents/com.spacevision.outrunner.plist && launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.spacevision.outrunner.plist
  ```

- If a test killed a container, remove only the name you killed (`docker rm -f <that name>`). Never use a pattern.

Never kill outrunner by name. Never run `colima stop`. Never use `brew services start outrunner`. The evidence in `~/outrunner-verify/` is kept.

## Helpers

| Script | Invocation | Effect |
| --- | --- | --- |
| `scripts/local-smoke.sh` | `scripts/local-smoke.sh [dir]` | Builds and runs 9 offline CLI cases. Exits non-zero on any failure. |
| `scripts/job-timeline.sh` | `scripts/job-timeline.sh <run-id> [repo] [label] [slots]` | Read-only. Prints the per-job timeline and the concurrency/handover summary. |

Both scripts need `go`, `gh` (logged in with read access to the org), and `jq`.
