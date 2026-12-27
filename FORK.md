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
schedule. On the release branch, tag the merged commit `inf0-v<upstream version>-<n>` (not `v*`: upstream's
`release.yml` fires on those) and push the tag:

```sh
git switch inf0/v2.7.2 && git pull
git tag -a inf0-v2.7.2-1 -m "inf0 1 on v2.7.2: <what's in it>"
git push origin inf0-v2.7.2-1
```

`fork-release.yml` runs the full test suite again, then builds `ghcr.io/inf0-dev/decypharr:v2.7.2-inf0.1` (amd64,
arm64) and signs it keyless with GitHub's OIDC identity for this workflow and tag. Consumers verify that signature
(subject `https://github.com/inf0-dev/decypharr/.github/workflows/fork-release.yml@refs/tags/inf0-v…`).

## Dependencies

Renovate (`renovate.json`) opens pull requests against the release branches: Go modules only for security fixes,
base images and the fork's own workflow actions whenever they update. They go through the same checks and review.

## Moving to a new upstream release

`git fetch upstream --tags`, create `inf0/v<new>` from the new tag, re-apply (cherry-pick) the patches upstream
hasn't fixed as pull requests, and release `inf0-v<new>-1`. If upstream has fixed everything, stop here and use its
image.
