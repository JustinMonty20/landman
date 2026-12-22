# syntax=docker/dockerfile:1@sha256:572cebbc2b15e6f84c077742952674889cb63cd5e9b80abdffcbe587b6f19183

FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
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

FROM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS runtime
ENV HOME=/tmp TMPDIR=/tmp
VOLUME ["/tmp"]
WORKDIR /work
STOPSIGNAL SIGTERM

FROM runtime AS ingestion
COPY containers/ingestion.apk.lock /usr/share/landman/packages.lock
RUN --mount=type=cache,target=/var/cache/apk,sharing=locked \
    --mount=type=bind,source=containers/install-runtime.sh,target=/install-runtime.sh \
    sh /install-runtime.sh
COPY --chmod=0555 --from=ingestion-build /out/landman /usr/local/bin/landman
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/landman"]

FROM runtime AS property-records
COPY containers/property-records.apk.lock /usr/share/landman/packages.lock
RUN --mount=type=cache,target=/var/cache/apk,sharing=locked \
    --mount=type=bind,source=containers/install-runtime.sh,target=/install-runtime.sh \
    sh /install-runtime.sh
COPY --chmod=0555 --from=property-records-build /out/property-records /usr/local/bin/property-records
ENV PROPERTY_RECORDS_CHROMIUM=/usr/bin/chromium
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/property-records"]
