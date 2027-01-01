# Renovate

Renovate runs only on `main` in `tbhb-dev/awerk`. Set `RENOVATE_ENABLED=true` to enable it. With `RENOVATE_WRITE_ENABLED=true`, scheduled runs can propose changes. Manual runs default to preview mode.

For the Renovate GitHub App installation on awerk, set `RENOVATE_CLIENT_ID` and `RENOVATE_PRIVATE_KEY` as Actions secrets. The workflow requests a token for this repository with Contents, Pull requests, Issues, and Workflows write access and Vulnerability alerts read access. Grant those permissions before the first run.

Review Renovate PRs through the normal GitHub process. For Bazel module updates, refresh `MODULE.bazel.lock` during review. A separate workflow checks the config using the same image as the Renovate job and doesn't need App credentials.

## Approval

Automatic review is a separate opt-in. It runs on `main` only when `RENOVATE_APPROVAL_ENABLED=true` and `RENOVATE_BOT_ID` contains the Renovate App bot's numeric GitHub user ID. Only enable it after the operator has authorized the reviewer and set up the `renovate-approval` environment for `main`.

Set `PIN_APPROVER_CLIENT_ID` and `PIN_APPROVER_PRIVATE_KEY` in that environment for the separately authorized approver App. Limit Pull requests write access to awerk. The Renovate App and the approver App must be distinct.

Configure the main branch rules to dismiss stale approvals, require approval of the last push, require the GitHub Actions `conclusion` check, and use a merge queue. Before submitting a review, the job checks signed commit and push provenance, the changed files, and successful CI at the exact head. Security, lockfile-only, digest-only, and ineligible changes wait for human review.
