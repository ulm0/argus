---
name: merge-deps
description: Merge the open Renovate dependency PRs safely - check each builds, squash-merge them in order, and verify main afterwards. Use when asked to merge dependency or Renovate PRs.
---

# Merge Renovate PRs

Renovate (`renovate.json`, `config:recommended`, no automerge) opens one PR per dependency. Each merge is a human decision; this skill makes it a checked one.

## Steps

1. **List them.** `gh api "repos/ulm0/argus/pulls?state=open&per_page=100" --jq '.[] | select(.user.login=="renovate[bot]") | "\(.number) \(.title)"'`. Merge only the PRs the user named. If they said "all", list them back first.
2. **Check each PR.** Each one needs:
   - **CI green** on its head commit. `CI` runs `go vet`, `go test -race` and `pnpm build`; CodeQL and Socket run too.
   - **`mergeable: true`** on the pull request.
   - **A careful read of the PR body for major bumps.** A major in pnpm, TypeScript, Next.js, Go or a GitHub Action can change behavior that CI does not cover, and pinned comments in the files may go stale (e.g. `release.yml`'s pnpm comment). Call these out.
3. **Merge in order, one at a time.** Order:
   1. GitHub Actions;
   2. Go modules;
   3. Web dev dependencies;
   4. Web runtime dependencies;
   5. Majors last.

   `gh api -X PUT repos/ulm0/argus/pulls/<n>/merge -f merge_method=squash`.

   A PR that conflicts after an earlier merge: Renovate rebases it on its next run. Ask for a rebase by ticking the box in the PR body, then come back to it. Do not push to Renovate's branch.
4. **Verify main.** After the last merge, on `origin/main`:

   ```sh
   go vet ./... && go test -race ./...
   cd web && pnpm install --frozen-lockfile && pnpm build
   ```

   Then wait for CI on main.
5. **Report.** List what merged, what was skipped and why, any new Renovate PR that appeared, and anything a major bump left to do.
