#!/usr/bin/env bash
# Build the public distribution. This script never pushes an image or creates a Git tag.
set -euo pipefail
version=${1:?Pass the version from lectivane-native/main.go}
out=${2:?Pass a new release directory containing the public source ZIP}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+-go\.[0-9]+$ ]]
[[ -d "$out" && ! -L "$out" && ! -e "$out/SHA256SUMS" ]]
[[ ! -e AGENTS.md && ! -e .env && ! -e .secrets && ! -e lectivane-native/data-native ]]
source_zip="lectivane-$version-sources.zip"
archive="lectivane-$version-linux-amd64.tar.gz"
[[ -s "$out/$source_zip" && ! -e "$out/$archive" ]]
image="ghcr.io/lectivane/lectivane:$version"
source_url="https://github.com/Lectivane/lectivane/archive/refs/tags/v$version.zip"
grep -Fxq "const version = \"$version\"" lectivane-native/main.go
grep -Fxq "    image: &lectivane_image $image" compose.ghcr.yaml
grep -Fq "$source_url" compose.ghcr.yaml
grep -Fxq "# Lectivane $version" RELEASE.md
grep -Fq "$image" README.md
artwork=(dune orwell prince selection jaquettes)
[[ ! -e lectivane-native/public/assets/portraits-2.webp ]]
for art in "${artwork[@]}"; do
    [[ -s "lectivane-native/public/assets/$art.webp" && ! -e "lectivane-native/public/assets/$art.png" ]]
done
compose=(docker compose --env-file /dev/null -f compose.ghcr.yaml)
"${compose[@]}" config --quiet
"${compose[@]}" --profile assistant config --format json | python3 -c '
import json, sys
services = json.load(sys.stdin)["services"]
assert set(services) == {"assistant", "lectivane"}
assert all("build" not in v and v["image"] == sys.argv[1] for v in services.values())
web = services["lectivane"]
assert web["ports"][0]["host_ip"] == "127.0.0.1" and web["read_only"]
assert web["environment"]["LECTIVANE_SOURCE_URL"] == sys.argv[2]
' "$image" "$source_url"

build=(docker buildx build --platform linux/amd64 --load --progress plain)
if [[ ${LECTIVANE_ROOTLESS_BUILD:-} == 1 ]]; then build+=(--network=host); fi
if [[ -n ${GITHUB_SHA:-} ]]; then
    [[ "$GITHUB_SHA" =~ ^[0-9a-f]{40}$ ]]
    build+=(--label "org.opencontainers.image.revision=$GITHUB_SHA")
fi
# Never replace someone else's tag in the build engine.
if docker image inspect "$image" >/dev/null 2>&1; then
    echo "The local tag $image already exists. Use a clean build engine." >&2
    exit 1
fi
probe=''
created=''
cleanup() {
    if [[ -n "$probe" ]]; then docker rm -fv "$probe" >/dev/null || true; fi
    if [[ -n "$created" && ${LECTIVANE_ROOTLESS_BUILD:-} == 1 ]] &&
       [[ $(docker image inspect "$image" --format '{{.Id}}' 2>/dev/null || true) == "$created" ]]; then
        docker image rm --no-prune "$image" >/dev/null || true
    fi
}
trap cleanup EXIT
"${build[@]}" --build-arg "LECTIVANE_SOURCE_URL=$source_url" \
    --label "org.opencontainers.image.version=$version" --tag "$image" .
created=$(docker image inspect --format '{{.Id}}' "$image")
[[ $(docker image inspect --format '{{.Os}}/{{.Architecture}} {{.Config.User}}' "$image") == 'linux/amd64 1000:1000' ]]
docker image save "$image" | gzip -n -3 > "$out/$archive"
gzip -t "$out/$archive"
docker image load -i "$out/$archive"
[[ $(docker image inspect --format '{{.Id}}' "$image") == "$created" ]]
probe=$(docker run --detach --pull=never --init --network none --read-only --cap-drop=ALL \
    --security-opt=no-new-privileges:true --tmpfs /tmp -v /config -v /data -e LECTIVANE_DATABASE_ENGINE=sqlite \
    --tmpfs /downloads:uid=1000,gid=1000 "$image")
for n in {1..30}; do
    if docker exec "$probe" lectivane -health >/dev/null 2>&1; then break; fi
    sleep 1
done
docker exec "$probe" lectivane -health
docker exec "$probe" wget -qO- http://127.0.0.1:8792/health |
    python3 -c 'import json,sys; p=json.load(sys.stdin); assert p["ok"] and p["version"] == sys.argv[1] and p["engine"]=="go"' "$version"
docker exec "$probe" wget -qO- http://127.0.0.1:8792/licence | grep -F "$source_url" >/dev/null
for file in agpl-3.0.txt notices.txt; do
    docker exec "$probe" cat "/usr/share/doc/lectivane/$file" | cmp "lectivane-native/public/assets/$file" -
done
for file in lectivane-native/public/assets/logos/* lectivane-native/public/assets/mark.svg; do
    docker exec "$probe" wget -qO- "http://127.0.0.1:8792/${file#lectivane-native/public/}" | cmp "$file" -
done
for art in "${artwork[@]}"; do
    docker exec "$probe" wget -qO- "http://127.0.0.1:8792/assets/$art.webp" | cmp "lectivane-native/public/assets/$art.webp" -
done
docker exec "$probe" sh -ec 'for d in /imports/*; do test "$(stat -c "%u:%g" "$d")" = 1000:1000; done'
cp compose.ghcr.yaml RELEASE.md "$out/"
cp .env.example "$out/env.example"
(
    cd "$out"
    sha256sum "$archive" "$source_zip" compose.ghcr.yaml env.example RELEASE.md > SHA256SUMS
    sha256sum --check SHA256SUMS
)
echo "Validated $image ($created) for Linux AMD64."
