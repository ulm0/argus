---
name: release
description: Cut an Argus release - pick the next version, tag main, watch release.yml, and check the published assets. Use when asked to release, publish a version, or tag.
---

# Release Argus

A release is a `vX.Y.Z` tag on `main`. `.github/workflows/release.yml` runs GoReleaser on the tag. GoReleaser builds the web export, then the binaries `argus_<version>_linux_{arm64,armv6,armv7}`, then `checksums.txt`, and publishes the GitHub release. The in-app updater and `argus upgrade` read that release.

## Steps

1. **Main must be green.** `git fetch origin main` and check the CI runs on its head commit. Stop if any check failed or is still running.
2. **Pick the version.** Find the last tag with `gh api repos/ulm0/argus/releases?per_page=1 --jq '.[0].tag_name'`. Then read `git log --oneline <last-tag>..origin/main`.
   - A new feature or a behavior change bumps minor.
   - Fixes and dependency updates only bump patch.
   - Show the user the log and your proposed version, and wait for a yes.
3. **Tag.** `git tag -a vX.Y.Z origin/main -m "vX.Y.Z"` then `git push origin vX.Y.Z`.
   - In a cloud session the proxy refuses tag pushes and `git/refs` writes (HTTP 403). Then give the user these exact commands, or point them to Releases → Draft a new release → new tag on `main`.
   - Do not retry other ways.
4. **Watch the workflow.** `gh api "repos/ulm0/argus/actions/runs?event=push&per_page=5"` finds the `Release` run for the tag. Wait for it to finish. On failure, read the job log and report the failing step.
5. **Check the assets.** `gh api repos/ulm0/argus/releases/tags/vX.Y.Z --jq '.assets[].name'` must list the three binaries and `checksums.txt`. Anything missing means the release is broken. Say so; do not delete or re-tag without the user.
6. Report the release URL and the version range it covers.

Never move or delete an existing tag: devices may already have updated to it.
