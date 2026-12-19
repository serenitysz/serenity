#!/usr/bin/env bash
# Proves that serenity reports the same diagnostics however it runs.
#
#   determinism.sh <serenity binary> <directory>
#
# The JSON document must be byte-identical with a cold cache, a warm cache, a single
# thread and caching off; an issue limit must pick the same issues every time.
set -euo pipefail

bin=$(realpath "$1")
target=$(realpath "$2")
ci=$(realpath "$(dirname "$0")")
summary=${GITHUB_STEP_SUMMARY:-/dev/null}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

jq '.performance.threads = 1' "$ci/corpus.json" > "$work/config-one-thread.json"
jq '.performance.caching = false' "$ci/corpus.json" > "$work/config-no-cache.json"

run() { # name config cache [flags...]
	local name=$1 config=$2 cache=$3
	shift 3
	local status=0
	(cd "$target" && SERENITY_CACHE_DIR="$work/$cache" "$bin" check -c "$config" --fail-on never -f "json=$work/$name.json" "$@" ./...) || status=$?
	[ "$status" -le 1 ] || { echo "::error title=determinism::the $name run exited with $status"; exit 1; }
	echo "$name: $(jq -c '.summary | {total, fixable, unsafeFixable}' "$work/$name.json")"
}

run cold "$ci/corpus.json" cache --max-issues 0
run warm "$ci/corpus.json" cache --max-issues 0
run one-thread "$work/config-one-thread.json" cache-one --max-issues 0
run no-cache "$work/config-no-cache.json" unused --max-issues 0
run limited-a "$ci/corpus.json" cache-limit-a --max-issues 500
run limited-b "$ci/corpus.json" cache-limit-a --max-issues 500
run limited-c "$work/config-no-cache.json" unused --max-issues 500

failed=0
same() { # reference other why
	if ! cmp -s "$work/$1.json" "$work/$2.json"; then
		echo "::error title=determinism::$2 differs from $1: $3"
		diff <(jq -c '.diagnostics[]' "$work/$1.json") <(jq -c '.diagnostics[]' "$work/$2.json") | head -20 || true
		failed=1
	fi
}

same cold warm "a cached run must report what a cold run reported"
same cold one-thread "the thread count must not change the result"
same cold no-cache "caching must not change the result"
same limited-a limited-b "a limited run must pick the same issues with a warm cache"
same limited-a limited-c "a limited run must pick the same issues without a cache"

total=$(jq .summary.total "$work/cold.json")
if [ "$failed" = 0 ]; then
	echo "| determinism | :white_check_mark: $total diagnostics, identical across 7 runs |" >> "$summary"
else
	echo "| determinism | :x: runs disagree on $target |" >> "$summary"
fi
exit "$failed"
