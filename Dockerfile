FROM golang:1.27.5-alpine AS sources
WORKDIR /src
ENV CGO_ENABLED=0
COPY lectivane-native/go.mod lectivane-native/go.sum ./
RUN go mod download && go mod verify
# Seuls les fichiers embarqués et le code Go sont autorisés par .dockerignore.
COPY lectivane-native/ ./

# Cible de vérification séparée. Le compilateur C reste hors de l’image livrée.
FROM sources AS race
RUN apk add --no-cache 'build-base>=0.5-r4' && \
    CGO_ENABLED=1 go test -mod=readonly -race -timeout=20m -count=1 -shuffle=on ./...

FROM sources AS build
RUN test ! -e data-native && test ! -e downloads-native && test ! -e .env && \
    go vet -mod=readonly ./... && go test -mod=readonly ./... && \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags="-s -w" -o /lectivane .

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
    mkdir -p /data /downloads /incoming /imports/calibre /imports/grimmory /imports/bookorbit /imports/kavita /imports/komga \
        /imports/jellyfin /imports/audiobookshelf && \
    chown 1000:1000 /data /downloads /imports/*
COPY --from=build /lectivane /usr/local/bin/lectivane
COPY --from=build /src/public/assets/agpl-3.0.txt /src/public/assets/notices.txt /usr/share/doc/lectivane/
USER 1000:1000
EXPOSE 8792
HEALTHCHECK --interval=15s --timeout=6s --start-period=5s --retries=3 CMD ["lectivane","-health"]
ENTRYPOINT ["lectivane"]
