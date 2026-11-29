# Agent Note: The conflict label job reads one pull request per pull request run

Status: implemented

## Problem

`.github/workflows/conflict-label.yml` ran on every push to main and on every push to a pull request, and each run read every open pull request with `GET /pulls/{number}`, up to four times each while `mergeable` was still null. The job uses the repository's `GITHUB_TOKEN`, whose hourly request quota every workflow in the repository shares. On 2026-11-28 the repository had over 300 open pull requests and dozens of pushes an hour, so a single run cost 300 to 1,200 requests, the quota stayed empty, and every job that calls the API failed with "API rate limit exceeded for installation": the conflict label job itself, and `CodeQL / go` and `CodeQL / actions`, which upload their results through the API, on main and on every pull request.

## Decision

- A pull request run (`pull_request_target`) reads only that pull request: one label lookup and at most four reads of `mergeable`.
- A push to main still sweeps every open pull request, because a new commit on main can make any of them conflict, but reads each at most twice: a first pass that asks GitHub to compute `mergeable` and labels those it already knows, then, a minute later, a second pass over those that were still null. Anything still null is left for the next run.

## Alternatives considered

- **Keep the full sweep on pull request runs**: it only re-labels other pull requests, which the next push to main does anyway, at a cost that grows with the number of open pull requests times the number of pushes.
- **Read `mergeable` from a bulk GraphQL listing**: one request per hundred pull requests, but bulk listings never make GitHub compute `mergeable`, so it stays UNKNOWN there right after a push.
- **A personal access token or a GitHub App token with its own quota**: moves the cost instead of removing it, and adds a secret to manage.

## Consequences

- A sweep on main costs at most twice the number of open pull requests; consecutive pushes to main cancel the older sweep through the concurrency group.
- After a push to main, a pull request that becomes conflicting is labelled by that sweep, or by its own next push if GitHub had not computed it within the minute.
