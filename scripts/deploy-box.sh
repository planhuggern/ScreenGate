#!/usr/bin/env bash
set -euo pipefail

main() {
    cd "$HOME/ScreenGate"
    local stamp checkout_url actions_url tip deployed runs container previous_image image
    stamp=$(git rev-parse --git-path screengate-deployed)
    exec 9>"$stamp.lock"
    flock -n 9 || return 0

    if [[ $(git branch --show-current) != ai || -n $(git status --porcelain) ]]; then
        echo "ScreenGate must be on a clean ai branch" >&2
        return 1
    fi

    checkout_url=https://github.com/planhuggern/ScreenGate.git
    actions_url=https://api.github.com/repos/planhuggern/ScreenGate/actions/workflows/deploy.yml/runs
    deployed=$(cat "$stamp")
    tip=$(GIT_TERMINAL_PROMPT=0 git ls-remote --exit-code "$checkout_url" refs/heads/ai)
    tip=${tip%%$'\t'*}
    [[ $tip =~ ^[0-9a-f]{40}$ && $deployed =~ ^[0-9a-f]{40}$ ]] || return 1
    [[ $tip != "$deployed" ]] || return 0
    if [[ -f "$stamp.failed" && $(cat "$stamp.failed") == "$tip" ]]; then
        return 0
    fi

    runs=$(curl --fail --silent --show-error --max-time 20 \
        -H 'Accept: application/vnd.github+json' \
        -H 'X-GitHub-Api-Version: 2026-03-10' \
        "$actions_url?branch=ai&event=push&head_sha=$tip&per_page=1")
    if [[ $(jq -r --arg sha "$tip" '.workflow_runs[0] | .head_sha == $sha and .conclusion == "success"' <<< "$runs") != true ]]; then
        return 0
    fi

    GIT_TERMINAL_PROMPT=0 git fetch "$checkout_url" refs/heads/ai:refs/remotes/origin/ai
    # A new push may have moved the branch while we were checking its status.
    [[ $(git rev-parse FETCH_HEAD) == "$tip" ]] || return 0
    git merge --ff-only "$tip"
    [[ $(git rev-parse HEAD) == "$tip" ]] || return 1

    container=$(docker compose ps -aq screengate)
    previous_image=$(docker inspect --format '{{.Image}}' "$container")
    image=$(docker compose config --format json | jq -er '.services.screengate.image // (.name + "-screengate")')
    docker compose build screengate

    if docker compose stop screengate && start_and_check; then
        printf '%s\n' "$tip" > "$stamp.tmp"
        mv "$stamp.tmp" "$stamp"
        echo "Deployed ScreenGate $tip"
        return 0
    fi

    printf '%s\n' "$tip" > "$stamp.failed"
    echo "Deployment failed. Restoring ScreenGate image $previous_image." >&2
    docker image tag "$previous_image" "$image"
    start_and_check
    return 1
}

start_and_check() {
    docker compose up -d --no-deps --force-recreate --wait --wait-timeout 60 screengate &&
        curl --fail --silent --show-error --max-time 10 http://127.0.0.1:8081/healthz |
        jq -e '.status == "ok"' >/dev/null
}

main "$@"
