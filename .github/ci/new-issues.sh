#!/usr/bin/env bash
# Fails when a change adds serenity issues to serenity itself.
#
#   new-issues.sh <serenity binary> <base commit>
#
# The same binary and the same (head) config lint the base and the head trees. An issue is
# identified by its rule, file, message (which names the function) and the text of its
# line, with numbers blanked out, so moved code and a long function that grew are not new;
# only occurrences beyond the base's count are. New issues become annotations on the diff, and
# the job fails if any of them is at or above failOn.
set -euo pipefail

bin=$(realpath "$1")
base=$2
head=$(pwd)
summary=${GITHUB_STEP_SUMMARY:-/dev/null}
work=$(mktemp -d)
trap 'git -C "$head" worktree remove --force "$work/base" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

config=$(realpath serenity.json)
lint() { (cd "$1" && SERENITY_CACHE_DIR="$work/cache-$2" "$bin" check -c "$config" --max-issues 0 -f "json=$work/$2.json" ./...) || [ $? -le 1 ]; }

git worktree add --quiet --detach "$work/base" "$base"
lint "$work/base" base
lint "$head" head

# key -> how many more times it occurs in head than in base, then the head diagnostics
# beyond the base's count.
jq -n --slurpfile base "$work/base.json" --slurpfile head "$work/head.json" '
  def key: [.rule, .path, (.message | gsub("[0-9]+"; "#")), (.source // "" | gsub("^\\s+|\\s+$"; ""))] | tostring;
  ($base[0].diagnostics | group_by(key) | map({key: (.[0] | key), value: length}) | from_entries) as $seen
  | $head[0].diagnostics | group_by(key)
  | map((.[0] | key) as $k | .[($seen[$k] // 0):][])
  | sort_by(.path, .line, .column)' > "$work/new.json"

rank() { case $1 in error) echo 3 ;; warn) echo 2 ;; info) echo 1 ;; *) echo 4 ;; esac; }
fail_on=$(jq -r .summary.failOn "$work/head.json")
threshold=$(rank "$fail_on")

count=$(jq length "$work/new.json")
blocking=0
while IFS=$'\t' read -r severity path line column rule message; do
	level=notice
	case $severity in error) level=error ;; warn) level=warning ;; esac
	echo "::$level file=$path,line=$line,col=$column,title=serenity $rule::$message"
	[ "$(rank "$severity")" -lt "$threshold" ] || blocking=$((blocking + 1))
done < <(jq -r '.[] | [.severity, .path, .line, .column, .rule, .message] | @tsv' "$work/new.json")

before=$(jq .summary.total "$work/base.json")
after=$(jq .summary.total "$work/head.json")
{
	echo "### Serenity on Serenity"
	echo
	echo "| | issues |"
	echo "|---|---|"
	echo "| base \`${base:0:7}\` | $before |"
	echo "| head | $after |"
	echo "| new | $count ($blocking at or above \`$fail_on\`) |"
	if [ "$count" -gt 0 ]; then
		echo
		echo "| rule | new |"
		echo "|---|---|"
		jq -r 'group_by(.rule) | map("| `\(.[0].rule)` | \(length) |") | .[]' "$work/new.json"
	fi
} >> "$summary"

echo "base $before issues, head $after, new $count ($blocking at or above $fail_on)"
[ "$blocking" = 0 ] || { echo "::error title=serenity::this change adds $blocking issues at or above $fail_on; fix them or suppress them with a reason"; exit 1; }
