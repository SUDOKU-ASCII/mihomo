#!/usr/bin/env bash
# report.sh TITLE BODY-FILE
#
# Opens an issue titled TITLE with the body, or if one is open already,
# comments on it, so that a failure that repeats every run stays one issue.
# Needs GH_TOKEN and GITHUB_REPOSITORY.
set -euo pipefail
title=$1 body=$2
run="$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID"
printf '\n\n[Run](%s)\n' "$run" >> "$body"
n=$(gh issue list -R "$GITHUB_REPOSITORY" --state open --search "in:title \"$title\"" --json number,title \
	--jq ".[] | select(.title == \"$title\") | .number" | head -n1)
if [ -n "$n" ]; then
	gh issue comment "$n" -R "$GITHUB_REPOSITORY" --body-file "$body"
else
	gh issue create -R "$GITHUB_REPOSITORY" --title "$title" --body-file "$body"
fi
