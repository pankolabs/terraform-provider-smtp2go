#!/usr/bin/env bash
set -euo pipefail
export RUNNER_TEMP GITHUB_REPOSITORY=example/provider GITHUB_RUN_ID=1 GITHUB_SERVER_URL=https://github.com
RUNNER_TEMP=$(mktemp -d)
trap 'rm -rf -- "${RUNNER_TEMP:?}"' EXIT

# Simulate two pages of issues and keep only notifications written by the bot.
gh() {
  case "$1 $2" in
    "api "*"/issues?"*)
      echo '[]'
      if [[ -f "$RUNNER_TEMP/body1" ]]; then
        echo '[{"number":42,"title":"Review SMTP2GO API changes"}]'
      fi ;;
    "api "*"/42/comments")
      echo '[]'
      if [[ -f "$RUNNER_TEMP/comment" ]]; then
        jq -Rs '[{user:{login:"github-actions[bot]"},body:.}]' "$RUNNER_TEMP/comment"
      fi ;;
    "api "*"/42") cat "$RUNNER_TEMP/body1" ;;
    "issue create") cp "$RUNNER_TEMP/body" "$RUNNER_TEMP/body1"; echo create ;;
    "issue comment") test "$3" = 42; cp "$RUNNER_TEMP/body" "$RUNNER_TEMP/comment"; echo comment ;;
    *) exit 1 ;;
  esac
}
export -f gh
echo '<!-- smtp2go-drift-unavailable -->' > "$RUNNER_TEMP/report"
test "$(bash scripts/notify.sh)" = create
grep -q '^@s04 ' "$RUNNER_TEMP/body1"
result=$(bash scripts/notify.sh)
test -z "$result"
printf '<!-- smtp2go-drift-%064d -->\n' 1 > "$RUNNER_TEMP/report"
test "$(bash scripts/notify.sh)" = comment
result=$(bash scripts/notify.sh)
test -z "$result"
