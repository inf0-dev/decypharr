# inf0-dev/decypharr

A minimal fork of [sirrobot01/decypharr](https://github.com/sirrobot01/decypharr): an upstream release plus a few
fixes, while upstream is quiet. Built and signed as `ghcr.io/inf0-dev/decypharr`. Once upstream releases the fixes,
switch back to its image and retire the fork.

## Branches

- `main`: an untouched mirror of upstream. Nothing of ours goes here.
- `inf0/v<version>`: a release branch, started from upstream's `v<version>` tag. Changes arrive only through pull
  requests, which need the **test**, **govulncheck** and **codeql** checks (`fork-ci.yml`) to pass, and a maintainer
  to merge them. No direct pushes, force pushes or deletion (repository rulesets).

## Patches on `inf0/v2.7.2`

Each patch is one reviewed pull request. See the merged PRs for the code and reasoning.

## Releasing

Releases are cut by hand, by a maintainer, when there's something to ship (a fix, a security update). There's no
schedule. One name is used for the git tag, the image tag and the version Decypharr reports:
`v<upstream version>-inf0.<n>`, counting up from 1 per upstream version (`v2.7.2-inf0.1`, `v2.7.2-inf0.2`, …,
then `v2.8.0-inf0.1`). Only org admins can create these tags (repository ruleset).

Tag the merged head of the release branch and push the tag. Check `git log` first: the tag must be on the merge of
the last pull request, not an older commit:

```sh
git fetch origin
git switch inf0/v2.7.2 && git reset --hard origin/inf0/v2.7.2
git log --oneline -1
git tag -a v2.7.2-inf0.1 -m "v2.7.2-inf0.1: <what's in it>"
git push origin v2.7.2-inf0.1
```

`fork-release.yml` runs the full test suite again, then builds `ghcr.io/inf0-dev/decypharr:v2.7.2-inf0.1` (amd64,
arm64) and signs it keyless with GitHub's OIDC identity for this workflow and tag. Consumers verify that signature
(subject `https://github.com/inf0-dev/decypharr/.github/workflows/fork-release.yml@refs/tags/v…-inf0.…`).

Upstream's workflows (`release.yml`, `beta-docker.yml`, `deploy-docs.yml`) stay in the tree as upstream has them but
are disabled in this repository's Actions settings: `release.yml` would otherwise also fire on these `v*` tags.

## Dependencies

Renovate (`renovate.json`) opens pull requests against the release branches: Go modules only for security fixes,
base images and the fork's own workflow actions whenever they update. They go through the same checks and review.

## Moving to a new upstream release

`git fetch upstream --tags`, create `inf0/v<new>` from the new tag, re-apply (cherry-pick) the patches upstream
hasn't fixed as pull requests, and release `v<new>-inf0.1`. If upstream has fixed everything, stop here and use its
image.
