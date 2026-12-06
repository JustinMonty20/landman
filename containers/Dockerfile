# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183
ARG GO_IMAGE=golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280
ARG RUNTIME_IMAGE=alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf

FROM ${GO_IMAGE} AS build
ARG TARGETOS
ARG TARGETARCH
ENV CGO_ENABLED=0 GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY internal/ internal/
COPY cmd/landman/ cmd/landman/
COPY cmd/property-records/ cmd/property-records/
RUN test "$TARGETOS/$TARGETARCH" = linux/amd64

FROM build AS ingestion-build
RUN --network=none --mount=type=cache,target=/root/.cache/go-build \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/landman ./cmd/landman

FROM build AS property-records-build
RUN --network=none --mount=type=cache,target=/root/.cache/go-build \
    go build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w -buildid=' -o /out/property-records ./cmd/property-records

FROM ${RUNTIME_IMAGE} AS ingestion
COPY containers/ingestion.apk.lock /usr/share/landman/packages.lock
RUN --mount=type=cache,target=/var/cache/apk,sharing=locked \
    apk --update-cache --cache-dir /var/cache/apk add $(cat /usr/share/landman/packages.lock) \
    && addgroup -g 10001 landman && adduser -D -H -u 10001 -G landman landman \
    && mkdir -p /work && chown 10001:10001 /work \
    && find / -xdev -type f -perm /6000 -exec chmod a-s {} +
COPY --from=ingestion-build /out/landman /usr/local/bin/landman
ENV HOME=/tmp TMPDIR=/tmp
VOLUME ["/tmp"]
WORKDIR /work
USER 10001:10001
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/landman"]

FROM ${RUNTIME_IMAGE} AS property-records
COPY containers/property-records.apk.lock /usr/share/landman/packages.lock
RUN --mount=type=cache,target=/var/cache/apk,sharing=locked \
    apk --update-cache --cache-dir /var/cache/apk add $(cat /usr/share/landman/packages.lock) \
    && addgroup -g 10001 landman && adduser -D -H -u 10001 -G landman landman \
    && mkdir -p /work && chown 10001:10001 /work \
    && find / -xdev -type f -perm /6000 -exec chmod a-s {} +
COPY --from=property-records-build /out/property-records /usr/local/bin/property-records
ENV HOME=/tmp TMPDIR=/tmp PROPERTY_RECORDS_CHROMIUM=/usr/bin/chromium
VOLUME ["/tmp"]
WORKDIR /work
USER 10001:10001
STOPSIGNAL SIGTERM
ENTRYPOINT ["/usr/local/bin/property-records"]
