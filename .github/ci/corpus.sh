#!/usr/bin/env bash
# Proves that serenity's safe fixes keep a real module correct.
#
#   corpus.sh <serenity binary> <module@version> [test]
#
# The module is copied from the module cache. If it builds before the fixes, it must
# still build, keep every comment and be as gofmt-clean as before after `serenity check --write`.
# go vet and, with "test", the tests must pass after the fixes if they passed before. A second --write must change nothing. An unsafe run must not crash.
set -euo pipefail

bin=$(realpath "$1")
mod=$2
run_tests=${3:-}
config=$(realpath "$(dirname "$0")/corpus.json")
summary=${GITHUB_STEP_SUMMARY:-/dev/null}

work=$(mktemp -d)
trap 'chmod -R u+w "$work" 2>/dev/null; rm -rf "$work"' EXIT

src=$(go mod download -json "$mod" | jq -r .Dir)
cp -R "$src" "$work/m"
chmod -R u+w "$work/m"
cd "$work/m"

export GOFLAGS=-mod=mod GOTOOLCHAIN=local SERENITY_CACHE_DIR="$work/cache"
git init -q && git add -A && git -c user.name=ci -c user.email=ci@localhost commit -qm base

fail() { echo "::error title=$mod::$1"; echo "| \`$mod\` | :x: $1 |" >> "$summary"; exit 1; }
lint() { "$bin" check -c "$config" --max-issues 0 --fail-on never "$@" ./...; }
# The words of every // comment. A fix may move one with its code, so their order does not count. The spaces are for
# use-comment-spacing, and the lines with the systems that a file is for are for no-redundant-build-tags.
comments() { git ls-files -z '*.go' | xargs -0 cat | grep -o '//.*' | grep -vE '^//(go:build| ?\+build) ' | tr -d ' \t' | sort | sha256sum; }
unformatted() { git ls-files -z '*.go' | xargs -0 gofmt -l 2>/dev/null | sort; }

if ! go build ./... >/dev/null 2>&1; then
	echo "::notice title=$mod::does not build with $(go env GOVERSION) before the fixes; skipped"
	echo "| \`$mod\` | skipped: does not build before the fixes |" >> "$summary"
	exit 0
fi

vet_before=
if go vet ./... >/dev/null 2>&1; then vet_before=pass; fi
tests_before=
if [ "$run_tests" = test ] && go test -short -count=1 ./... >/dev/null 2>&1; then tests_before=pass; fi

before=$(comments)
unformatted_before=$(unformatted)
lint -f json=../first.json --write || fail "serenity --write exited with $?"
fixed=$(jq .summary.fixed ../first.json)
files=$(git diff --name-only | wc -l)

go build ./... 2>../build.txt || { cat ../build.txt; fail "does not build after $fixed fixes"; }
if [ "$vet_before" = pass ]; then
	go vet ./... 2>../vet.txt || { cat ../vet.txt; fail "go vet fails after $fixed fixes"; }
fi
[ "$unformatted_before" = "$(unformatted)" ] || fail "the fixes changed which files are gofmt-clean"
after=$(comments)
[ "$before" = "$after" ] || { git diff; fail "the fixes changed the text of comments"; }

tests=n/a
if [ "$tests_before" = pass ]; then
	go test -short -count=1 ./... >../test.txt 2>&1 || { tail -40 ../test.txt; fail "tests fail after $fixed fixes"; }
	tests=pass
fi

git add -A && git -c user.name=ci -c user.email=ci@localhost commit -qm fixed --allow-empty
lint -f json=../second.json --write || fail "second serenity --write exited with $?"
again=$(jq .summary.fixed ../second.json)
[ "$again" = 0 ] && git diff --quiet || { git diff --stat; fail "a second --write applied $again more fixes"; }

status=0
lint -f json=../unsafe.json --write --unsafe || status=$?
[ "$status" -le 1 ] || fail "serenity --write --unsafe exited with $status"

vet=${vet_before:-n/a}
echo "| \`$mod\` | :white_check_mark: $fixed fixes in $files files, vet $vet, tests $tests |" >> "$summary"
echo "$mod: $fixed fixes in $files files, vet $vet, tests $tests"
