# Startup and config validation

outrunner refuses to start, with a one-line reason, when its config or flags are wrong. It never half-starts against GitHub.

## Sub-features

- `cfg-missing`: a missing config file gives `read config`.
- `cfg-empty`: no runners gives `no runners configured`.
- `cfg-labels`: a runner without labels gives `runner "<name>": labels are required`.
- `cfg-provisioner`: a runner without docker/libvirt/tart gives `must specify docker, libvirt, or tart`.
- `cfg-token`: with no token from any source, you get `no token provided`.
- `cfg-version`: `--version` prints the build stamp.

## How to get to it (user POV)

- `outrunner --config <path>` on the command line, or a service start with a bad `/opt/homebrew/etc/outrunner/config.yml`.

## Driving it with local-smoke

Preconditions:

- `go` is available. No token is in the environment. The script runs the binary under `env -i` regardless.

- **Run.** Run `scripts/local-smoke.sh`. Cases `missing-config`, `no-runners`, `no-labels`, `no-provisioner`, `no-token` and `version` must PASS, each with a non-zero exit except `version`.
- **Proof.** `cases/<id>.txt` holds the command, the output and the exit code. `summary.txt` holds the totals.

## Gotchas

- Do not add a case that gets past token resolution. The next step contacts GitHub, and that needs a real PAT, which is off-limits.
- The fixtures use `https://github.com/example/example`, which is never contacted.
