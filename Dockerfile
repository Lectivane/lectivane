FROM golang:1.27.5-alpine AS sources
WORKDIR /src
ENV CGO_ENABLED=0
COPY lectivane-native/go.mod lectivane-native/go.sum ./
RUN go mod download && go mod verify
# Seuls les fichiers embarqués et le code Go sont autorisés par .dockerignore.
COPY lectivane-native/ ./

# Cible de vérification séparée. Le compilateur C reste hors de l’image livrée.
FROM sources AS race
# Répartir uniquement les gros paquets entre processus indépendants. Go conserve
# les options de test, le détecteur de concurrence et le répertoire du paquet.
COPY <<'SH' /tmp/race.sh
set -eu
workers=$(nproc)
if [ "$workers" -gt 4 ]; then workers=4; fi
if [ "$workers" -lt 2 ]; then exec "$@"; fi
dir=$(mktemp -d)
"$1" -test.list '^(Test|Example|Fuzz)' > "$dir/list"
if [ "$(wc -l < "$dir/list")" -lt 100 ]; then exec "$@"; fi
awk -v n="$workers" -v dir="$dir" '
  !/^(Test|Example|Fuzz)/ { exit 1 }
  { print > (dir "/batch-" (NR % n)) }
' "$dir/list"
cat "$dir"/batch-* | sort > "$dir/actual"
sort "$dir/list" > "$dir/expected"
cmp "$dir/actual" "$dir/expected"
pids=""
for batch in "$dir"/batch-*; do
  names=$(awk '{printf "%s%s", (NR==1 ? "" : "|"), $0}' "$batch")
  "$@" -test.run="^($names)$" &
  pids="$pids $!"
done
status=0
for pid in $pids; do wait "$pid" || status=1; done
exit "$status"
SH
RUN apk add --no-cache 'build-base>=0.5-r4' && \
    CGO_ENABLED=1 go test -mod=readonly -race -exec 'sh /tmp/race.sh' -timeout=30m -count=1 -shuffle=on ./...

FROM sources AS build
RUN test ! -e data-native && test ! -e downloads-native && test ! -e .env && \
    go vet -mod=readonly ./... && go test -mod=readonly ./... && \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w -X main.container=docker" -o /lectivane .

FROM alpine:3.25 AS runtime
ARG LECTIVANE_SOURCE_URL=""
LABEL org.opencontainers.image.title="Lectivane" \
      org.opencontainers.image.source="https://github.com/Lectivane/lectivane" \
      org.opencontainers.image.licenses="AGPL-3.0-only"
WORKDIR /app
ENV HOST=0.0.0.0 PORT=8792 DATA_DIR=/data DOWNLOAD_DIR=/downloads \
    TZ=Europe/Paris LECTIVANE_DEFAULT_LANGUAGE=fr LECTIVANE_SOURCE_URL=${LECTIVANE_SOURCE_URL}
RUN apk add --no-cache --upgrade 'busybox>=1.38.0-r12' 'busybox-binsh>=1.38.0-r12' 'ssl_client>=1.38.0-r12' \
    'ca-certificates>=20261020-r0' 'ffmpeg>=9.1-r0' 'tzdata>=2026f-r0' && \
    mkdir -p /config /data /downloads /incoming /imports/calibre /imports/grimmory /imports/bookorbit /imports/kavita /imports/komga \
        /imports/jellyfin /imports/audiobookshelf && \
    chown 1000:1000 /config /data /downloads /imports/* && chmod 0700 /config /data
COPY --from=build /lectivane /usr/local/bin/lectivane
COPY --from=build /src/public/assets/agpl-3.0.txt /src/public/assets/notices.txt /usr/share/doc/lectivane/
USER 1000:1000
EXPOSE 8792
HEALTHCHECK --interval=15s --timeout=6s --start-period=5s --retries=3 CMD ["lectivane","-health"]
ENTRYPOINT ["lectivane"]
