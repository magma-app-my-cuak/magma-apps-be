#!/bin/sh
set -eu

: "${CUAK_APP_IMAGE:?Set the published app image}"
: "${CUAK_WORKER_IMAGE:?Set the published worker image}"
: "${CUAK_COMPOSE_BASE:?Set the base Compose configuration}"
: "${CUAK_COMPOSE_RELEASE:?Set the release Compose configuration}"
: "${GHCR_USERNAME:?Set the GHCR username}"
: "${GHCR_TOKEN:?Set the GHCR token}"

deploy_path=${DEPLOY_PATH:-"$HOME/${REPOSITORY_NAME:?Set the repository name or DEPLOY_PATH}"}
cd "$deploy_path"
deploy_path=$(pwd -P)
env_file="$deploy_path/config/.env"
if [ ! -f "$env_file" ]; then
    printf 'Missing VPS configuration: %s\n' "$env_file" >&2
    exit 1
fi

release_dir=$(mktemp -d "$deploy_path/config/deploy-release.XXXXXX")
mkdir "$release_dir/docker"
trap 'rm -f "$release_dir/compose.yaml" "$release_dir/compose.deploy.yaml" "$release_dir/docker/config.json"; rmdir "$release_dir/docker" "$release_dir"' EXIT

printf '%s' "$CUAK_COMPOSE_BASE" | base64 -d > "$release_dir/compose.yaml"
printf '%s' "$CUAK_COMPOSE_RELEASE" | base64 -d > "$release_dir/compose.deploy.yaml"
if [ ! -s "$release_dir/compose.yaml" ] || [ ! -s "$release_dir/compose.deploy.yaml" ]; then
    printf 'The deployment Compose configuration is empty.\n' >&2
    exit 1
fi

registry_config="$release_dir/docker"
export CUAK_APP_IMAGE CUAK_WORKER_IMAGE
export CUAK_ENV_FILE="$env_file"

compose() {
    docker compose --project-directory "$deploy_path" --env-file "$env_file" \
        -f "$release_dir/compose.yaml" -f "$release_dir/compose.deploy.yaml" "$@"
}

compose config --quiet
printf '%s\n' "$GHCR_TOKEN" | docker --config "$registry_config" login ghcr.io -u "$GHCR_USERNAME" --password-stdin
unset GHCR_TOKEN

docker --config "$registry_config" pull "$CUAK_APP_IMAGE"
docker --config "$registry_config" pull "$CUAK_WORKER_IMAGE"
compose up -d --no-build --wait --wait-timeout 120 db redis
compose run --rm --no-deps migrate
compose up -d --no-build --no-deps --wait --wait-timeout 120 app worker
compose ps app worker
