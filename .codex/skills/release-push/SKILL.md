---
name: release-push
description: Tag and push a Uniface monorepo release in one step — root module plus all 8 submodules on a shared version via scripts/tag.sh --push. Use when the user wants to release, bump the version, publish a new version, or cut and push a tag; auto-suggests the next semver from existing git tags, shows a dry-run preview, then creates and pushes all tags together.
---

# Release (Push)

Cut and push a release for the Uniface monorepo in one step. One shared
version across the root module and all 8 submodules (`lab/` excluded —
it has its own `go.mod` and is intentionally not tagged).

The name encodes intent: invoking `release-push` means **tag + push
together**. If the user only wants local tags, drop the `-push` suffix
in conversation and use `scripts/tag.sh <version>` directly.

## Workflow

1. **Check state**
   - `git status --short` → if dirty, stop and ask the user to commit first.
   - `git tag -l | sort -V | tail -5` → confirm the highest existing tag.

2. **Propose version**
   - If the user gave an explicit version, validate it and use it.
   - Otherwise suggest a bump from the highest existing tag:
     ```bash
     python3 .codex/skills/release-push/scripts/next-version.py --bump <patch|minor|major>
     ```
     Default `--bump` is `patch`. Script reads `git tag -l`, takes the
     maximum semver (root + submodule tags), drops any prerelease suffix,
     and applies the bump. Ignores `lab/` (which has no `vX.Y.Z` tags).

3. **Dry-run preview** — mandatory before the real push:
   ```bash
   ./scripts/tag.sh <version> --dry-run
   ```
   Show the user the 9 planned tags and the commit SHA. Wait for a short
   explicit "go" / "yes" / "确认" before proceeding.

4. **Tag and push in one step**:
   ```bash
   ./scripts/tag.sh <version> --push
   ```
   Or via Makefile: `make tag V=<version> PUSH=1`. This both creates the
   9 local tags and pushes them to `origin`.

## Conventions in this repo

- Root tag: `vX.Y.Z` (no path prefix).
- Submodule tag: `pkg/<path>/vX.Y.Z`.
- Both share the same version per release — that's why a single tag script
  covers the whole monorepo.
- `lab/` is NOT tagged. Don't include it.
- Pre-release tags (`v0.3.0-rc.1`) work; the script drops `-rc.*` on bump
  because cutting a release leaves prerelease.

## Safety

- Never bypass `--dry-run` on the first attempt.
- One explicit confirmation between dry-run and `--push` is required;
  don't add a second one (this skill exists to skip the second).
- If `git status` is dirty, stop and ask.
- If `git push` fails (auth, network, remote rejection), stop and surface
  the error verbatim — do not retry blindly.
