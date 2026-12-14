#!/usr/bin/env bash
# Job timeline for one GitHub Actions run, limited to jobs that ran on outrunner.
# Prints each job, then peak concurrency and slot handovers.
#
# Usage: job-timeline.sh <run-id> [repo] [label] [slots]
#   repo  default SpaceVision-ai/space-vision-platform
#   label default outrunner   (a runs-on label only outrunner serves)
#   slots default 4           (max_runners of the scale set)
#
# handover k = start of the (slots+k)-th job minus the k-th completion:
# the time a freed slot sat empty before the next job began. It only means
# "idle slot" when that job was already queued; queue_wait shows that.
set -euo pipefail
run=${1:?run id}; repo=${2:-SpaceVision-ai/space-vision-platform}; label=${3:-outrunner}; slots=${4:-4}

jobs=$(gh api "repos/$repo/actions/runs/$run/jobs?per_page=100" \
  --jq "[.jobs[] | select(.labels|index(\"$label\")) | select(.started_at != null)]")
n=$(jq length <<<"$jobs")
[ "$n" -gt 0 ] || { echo "no jobs with label '$label' in run $run"; exit 1; }

echo "run $run ($repo), $n jobs on '$label', slots=$slots"
printf 'start\tend\tqueue_wait\trunner\tconclusion\tname\n'
jq -r 'sort_by(.started_at)[] |
  [.started_at[11:19], (.completed_at // "running")[11:19],
   ((.started_at|fromdateiso8601) - (.created_at|fromdateiso8601) | tostring + "s"),
   .runner_name, (.conclusion // "-"), .name] | @tsv' <<<"$jobs"

jq -r --argjson slots "$slots" '
  def t: fromdateiso8601;
  ([.[] | select(.completed_at != null)]) as $done |
  ([.[] | {at: (.started_at|t), d: 1}] + [$done[] | {at: (.completed_at|t), d: -1}]
   | sort_by(.at, .d)
   | reduce .[] as $e ({cur: 0, peak: 0}; .cur += $e.d | .peak = ([.peak, .cur]|max))
   | .peak) as $peak |
  ([.[] | .started_at|t] | sort) as $starts |
  ([$done[] | .completed_at|t] | sort) as $ends |
  ([range($slots; $starts|length) | select(. - $slots < ($ends|length))
    | $starts[.] - $ends[. - $slots]]) as $hand |
  ((([.[] | select(.completed_at != null) | .completed_at|t] | max) // null) as $last |
   ($starts|min) as $first |
   "peak concurrency: \($peak)",
   "first \($slots) starts spread: \(if ($starts|length) >= $slots then ($starts[$slots-1] - $starts[0] | tostring) + "s" else "n/a" end)",
   "handovers: \(if ($hand|length) > 0 then ($hand | map(tostring + "s") | join(", ")) else "none (no job waited for a slot)" end)",
   "max handover: \(if ($hand|length) > 0 then ($hand|max|tostring) + "s" else "n/a" end)",
   "span first start -> last completion: \(if $last then ($last - $first | tostring) + "s" else "running" end)")
' <<<"$jobs"
