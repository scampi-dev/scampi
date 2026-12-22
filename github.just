repo := "scampi-dev/scampi"

# Help
# -----------------------------------------------------------------------------

[default]
[doc("Show this help message")]
@help *args:
  just --unsorted --list gh {{args}}

# Issues
# -----------------------------------------------------------------------------

[group('issues')]
[doc("List open issues (extra args pass through: --label kind/bug, --milestone N, --state closed, ...)")]
[positional-arguments]
list-issues *args:
  #!/usr/bin/env bash
  exec gh issue list --repo {{repo}} "$@"

[group('issues')]
[doc("Show full issue details (extras: --comments, --web)")]
[positional-arguments]
show-issue number *args:
  #!/usr/bin/env bash
  exec gh issue view --repo {{repo}} "$@"

[group('issues')]
[doc("Search issues (free-text query, gh search filter flags accepted)")]
[positional-arguments]
search-issues *args:
  #!/usr/bin/env bash
  exec gh search issues --repo {{repo}} "$@"

[group('issues')]
[doc("Create an issue (--title T --body-file path | --body text, --label L, --milestone M, --assignee U)")]
[positional-arguments]
create-issue *args:
  #!/usr/bin/env bash
  exec gh issue create --repo {{repo}} "$@"

[group('issues')]
[doc("Edit an issue (--add-label, --remove-label, --title, --body, --milestone, ...)")]
[positional-arguments]
update-issue number *args:
  #!/usr/bin/env bash
  exec gh issue edit --repo {{repo}} "$@"

# The reason values take a space, not a hyphen. `not-planned` is rejected,
# and a close that fails this way still exits 0 through a pipe.
[group('issues')]
[doc("Close an issue (extras: --reason 'completed|not planned|duplicate', --comment text)")]
[positional-arguments]
close-issue number *args:
  #!/usr/bin/env bash
  exec gh issue close --repo {{repo}} "$@"

[group('issues')]
[doc("Reopen an issue")]
reopen-issue number:
  gh issue reopen --repo {{repo}} {{number}}

[group('issues')]
[doc("Assign an issue to a user")]
assign-issue number user:
  gh issue edit --repo {{repo}} {{number}} --add-assignee {{user}}

[group('issues')]
[doc("Add a label to an issue (without removing existing labels)")]
add-label number label:
  gh issue edit --repo {{repo}} {{number}} --add-label '{{label}}'

[group('issues')]
[doc("Comment on an issue (--body text | --body-file path)")]
[positional-arguments]
comment-issue number *args:
  #!/usr/bin/env bash
  exec gh issue comment --repo {{repo}} "$@"

[group('issues')]
[doc("List the repo's labels")]
[positional-arguments]
list-labels *args:
  #!/usr/bin/env bash
  exec gh label list --repo {{repo}} "$@"

[group('issues')]
[doc("Create a label (--description D, --color HEX, --force to update an existing one)")]
[positional-arguments]
create-label name *args:
  #!/usr/bin/env bash
  exec gh label create --repo {{repo}} "$@"

[group('issues')]
[doc("Edit a label (--description D, --color HEX, --name NEW)")]
[positional-arguments]
edit-label name *args:
  #!/usr/bin/env bash
  exec gh label edit --repo {{repo}} "$@"

# Milestones
# -----------------------------------------------------------------------------
# gh has no first-class milestone subcommand, so these go through
# `gh api`. set-milestone uses --milestone with the TITLE string (gh
# accepts either title or number, but title reads better in scripts).

[group('milestones')]
[doc("List open milestones (--state closed for closed ones)")]
[positional-arguments]
list-milestones *args:
  #!/usr/bin/env bash
  state="open"
  for a in "$@"; do
    case "$a" in --state) shift; state="$1"; shift ;; esac
  done
  exec gh api "repos/{{repo}}/milestones?state=${state}" \
    --jq '.[] | "\(.number)\t\(.title)\t\(.open_issues) open / \(.closed_issues) closed"'

[group('milestones')]
[doc("Create a milestone")]
create-milestone title description="":
  gh api "repos/{{repo}}/milestones" -f title="{{title}}" -f description="{{description}}"

[group('milestones')]
[doc("Set milestone on an issue (by title)")]
set-milestone number title:
  gh issue edit --repo {{repo}} {{number}} --milestone "{{title}}"

[group('milestones')]
[doc("Close a milestone by number")]
close-milestone number:
  gh api -X PATCH "repos/{{repo}}/milestones/{{number}}" -f state=closed

# Pull requests
# -----------------------------------------------------------------------------

[group('prs')]
[doc("Open a PR (--head, --base, --title, --body-file, --assignee, --draft)")]
[positional-arguments]
open-pr *args:
  #!/usr/bin/env bash
  exec gh pr create --repo {{repo}} "$@"

[group('prs')]
[doc("List PRs (--state open|closed|merged, --label L, --author U)")]
[positional-arguments]
list-prs *args:
  #!/usr/bin/env bash
  exec gh pr list --repo {{repo}} "$@"

[group('prs')]
[doc("Edit a PR (--title, --body, --body-file, --add-label, ...)")]
[positional-arguments]
edit-pr number *args:
  #!/usr/bin/env bash
  exec gh pr edit --repo {{repo}} "$@"

[group('prs')]
[doc("Comment on a PR (--body text | --body-file path); also how you drive @dependabot")]
[positional-arguments]
comment-pr number *args:
  #!/usr/bin/env bash
  exec gh pr comment --repo {{repo}} "$@"

[group('prs')]
[doc("Show PR details (extras: --comments, --web)")]
[positional-arguments]
show-pr number *args:
  #!/usr/bin/env bash
  exec gh pr view --repo {{repo}} "$@"

[group('prs')]
[doc("List inline review comments on a PR")]
pr-comments number:
  gh api "repos/{{repo}}/pulls/{{number}}/comments"

[group('prs')]
[doc("Post a review with inline comments (file: reviews-API JSON with event, body, comments[])")]
review-pr number file:
  gh api --method POST "repos/{{repo}}/pulls/{{number}}/reviews" --input "{{file}}"

[group('prs')]
[doc("Show a PR's diff (--name-only for just the file list)")]
[positional-arguments]
pr-diff number *args:
  #!/usr/bin/env bash
  exec gh pr diff --repo {{repo}} "$@"

[group('prs')]
[doc("Show the latest workflow runs (ref: a branch or sha)")]
runs ref="main":
  gh api "repos/{{repo}}/actions/runs?branch={{ref}}&per_page=10" \
    --jq '.workflow_runs[] | [.name, .status, .conclusion, .head_sha[0:8]] | @tsv'

[group('prs')]
[doc("Show merge readiness of all open PRs (number, mergeable, merge state)")]
pr-status:
  #!/usr/bin/env bash
  set -euo pipefail
  gh pr list --repo {{repo}} --json number,mergeable,mergeStateStatus,title \
    --jq '.[] | [.number, .mergeable, .mergeStateStatus, .title] | @tsv'

[group('prs')]
[doc("Merge a PR (--squash|--merge|--rebase, --delete-branch, --auto)")]
[positional-arguments]
merge-pr number *args:
  #!/usr/bin/env bash
  exec gh pr merge --repo {{repo}} "$@"

[group('prs')]
[doc("Show PR checks / CI status")]
[positional-arguments]
pr-checks number *args:
  #!/usr/bin/env bash
  exec gh pr checks --repo {{repo}} "$@"

# Collaborators
# -----------------------------------------------------------------------------
# Repo-scoped on purpose. Org membership would hand out the org's base
# permission on every repo, scampi-infra included.

[group('access')]
[doc("List collaborators and their roles")]
collaborators:
  #!/usr/bin/env bash
  set -euo pipefail
  gh api "repos/{{repo}}/collaborators" --jq '.[] | [.login, .role_name] | @tsv'
  gh api "repos/{{repo}}/invitations" --jq '.[] | [.invitee.login, .permissions, "pending"] | @tsv'

[group('access')]
[doc("Invite a collaborator (perm: pull|triage|push|maintain|admin)")]
add-collaborator user perm="push":
  gh api -X PUT "repos/{{repo}}/collaborators/{{user}}" -f permission={{perm}}

[group('access')]
[doc("Remove a collaborator (does not revoke a pending invitation)")]
remove-collaborator user:
  gh api -X DELETE "repos/{{repo}}/collaborators/{{user}}"

[group('access')]
[doc("Show when a fork PR needs approval before CI runs")]
fork-ci-policy:
  gh api "repos/{{repo}}/actions/permissions/fork-pr-contributor-approval"

[group('access')]
[doc("Approve every workflow run waiting on maintainer consent")]
approve-fork-runs:
  #!/usr/bin/env bash
  set -euo pipefail
  gh api "repos/{{repo}}/actions/runs?status=action_required" --jq '.workflow_runs[].id' |
    while read -r id; do
      echo "approving run $id"
      gh api -X POST "repos/{{repo}}/actions/runs/$id/approve"
    done

[group('access')]
[doc("Set fork CI approval (policy: first_time_contributors_new_to_github|first_time_contributors|all_external_contributors)")]
set-fork-ci-policy policy:
  gh api -X PUT "repos/{{repo}}/actions/permissions/fork-pr-contributor-approval" -f approval_policy={{policy}}

# Security
# -----------------------------------------------------------------------------

[group('security')]
[doc("Summarize open Dependabot alerts by severity, package and manifest")]
alerts:
  #!/usr/bin/env bash
  set -euo pipefail
  gh api "repos/{{repo}}/dependabot/alerts?state=open&per_page=100" --paginate \
    --jq '.[] | [.security_advisory.severity, .dependency.package.name, .dependency.manifest_path] | @tsv' \
    | sort | uniq -c | sort -rn

[group('security')]
[doc("Show one Dependabot alert in full (number from `just gh alerts`)")]
alert number:
  gh api "repos/{{repo}}/dependabot/alerts/{{number}}"

[group('security')]
[doc("List open Dependabot alerts with their alert numbers")]
list-alerts:
  #!/usr/bin/env bash
  set -euo pipefail
  gh api "repos/{{repo}}/dependabot/alerts?state=open&per_page=100" --paginate \
    --jq '.[] | [.number, .security_advisory.severity, .dependency.package.name, .dependency.manifest_path] | @tsv'
