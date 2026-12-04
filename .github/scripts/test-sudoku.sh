#!/usr/bin/env bash
# test-sudoku.sh quick|full SUMMARY.md
#
# quick runs the sudoku tests only; full runs every test, of which only
# sudoku's may not fail (see classify-tests.py). Both check that the sudoku
# code still builds with the Go version of go.mod, as mihomo's oldest
# supported release does. Writes test.json and the summary; exits 1 if
# sudoku fails.
set -uo pipefail
mode=$1 summary=$2
here=$(cd "$(dirname "$0")" && pwd)
status=0
: > test.json

if [ "$mode" = full ]; then
	go test -json -count=1 -timeout 45m ./... >> test.json 2> build.log
else
	go test -json -count=1 ./transport/sudoku/... ./transport/tsudoku/... >> test.json 2> build.log
	go test -json -count=1 -run '(?i)sudoku' ./listener/inbound/ ./listener/ ./adapter/ >> test.json 2>> build.log
fi
python3 "$here/classify-tests.py" test.json "$summary" || status=1

# The language version of go.mod applies to every toolchain, but its
# standard library is only checked by the old toolchain itself.
gover=$(go list -m -f '{{.GoVersion}}')
pkgs=(./transport/sudoku/... ./transport/tsudoku/... ./listener/sudoku/ ./adapter/outbound/)
if ! GOTOOLCHAIN="go$gover" go build "${pkgs[@]}" > old.log 2>&1; then
	{
		echo "### ❌ sudoku does not build with Go $gover"
		echo; echo '```'; tail -n 80 old.log; echo '```'
	} >> "$summary"
	status=1
fi
grep -v '^go: downloading' build.log > build.log.tmp; mv build.log.tmp build.log
if [ -s build.log ]; then
	{ echo; echo "<details><summary>go test stderr</summary>"; echo; echo '```'; tail -n 80 build.log; echo '```'; echo "</details>"; } >> "$summary"
fi
exit $status
