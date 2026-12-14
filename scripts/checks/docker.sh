# shellcheck shell=sh
# Docker checks, run by scripts/check.sh: hadolint lints the Dockerfile (settings in
# .hadolint.yaml) and Compose checks each compose file, through the standalone docker-compose
# when there is one (CI installs it at a pinned version, so it wins over whatever compose plugin
# the runner has), otherwise docker compose. Neither needs the Docker daemon; building
# the image does: docker build . (docs/adr/0013 says why the image stays on Alpine).
COMPOSE_FILES="docker-compose.yml docker-compose.squelch.yml docker-compose.whisper-nvidia.yml mosquitto/docker-compose.yml"
compose_check() {
    for f in $COMPOSE_FILES; do
        "$@" -f "$f" config --quiet || return 1
    done
}
format_check() { :; }
lint() {
    command -v hadolint >/dev/null || {
        echo "hadolint is missing: install it (your package manager, or its release binary)." >&2
        return 1
    }
    hadolint Dockerfile || return 1
    if command -v docker-compose >/dev/null; then
        compose_check docker-compose
    elif docker compose version >/dev/null 2>&1; then
        compose_check docker compose
    else
        echo "Docker Compose is missing: install docker and its compose plugin, or docker-compose." >&2
        return 1
    fi
}
run_tests() { :; }
# Base images are pinned by digest in the Dockerfile and change only on purpose.
audit() { :; }
