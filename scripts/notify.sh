set -euo pipefail
report="$RUNNER_TEMP/report"
marker=$(tail -1 "$report")
grep -Eq '^<!-- smtp2go-drift-([0-9a-f]{64}|unavailable) -->$' <<<"$marker"
title='Review SMTP2GO API changes'
issue=$(gh api "repos/$GITHUB_REPOSITORY/issues?state=open&creator=github-actions%5Bbot%5D&per_page=100" --paginate |
  jq -sr --arg title "$title" 'add | map(select(.title == $title and .pull_request == null)) | first | .number // empty')
{
  echo "@s04 Please review the [SMTP2GO API check]($GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID)."
  echo
  echo "Check affected resources and tests before refreshing the baseline with \`python3 scripts/check_api.py --refresh\`."
  echo
  cat "$report"
} > "$RUNNER_TEMP/body"
if [[ -z "$issue" ]]; then
  gh issue create --title "$title" --body-file "$RUNNER_TEMP/body"
else
  previous=$(gh api "repos/$GITHUB_REPOSITORY/issues/$issue/comments" --paginate |
    jq -sr 'add | map(select(.user.login == "github-actions[bot]")) | last | .body // empty')
  if [[ -z "$previous" ]]; then
    previous=$(gh api "repos/$GITHUB_REPOSITORY/issues/$issue" --jq '.body')
  fi
  if [[ "$previous" != *"$marker"* ]]; then
    gh issue comment "$issue" --body-file "$RUNNER_TEMP/body"
  fi
fi
