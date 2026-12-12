# Build stage: cross-compile a static binary for the target arch. buildx sets
# TARGETOS/TARGETARCH; the stage itself runs on the native build platform for
# speed (Go cross-compiles without emulation). The image is pinned to a
# digest; Dependabot (.github/dependabot.yml) keeps it current.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine@sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd AS build
RUN apk add --no-cache ca-certificates
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH TARGETVARIANT
# GOARM comes from the variant (linux/arm/v6 → 6); empty for other arches.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH GOARM=${TARGETVARIANT#v} \
    go build -trimpath -ldflags="-s -w" -o /out/dlcars ./cmd/dlcars

# The app image: scratch + CA certs + the static binary (~10-15 MB, no
# shell). It runs as root, like most apps, to read the Supervisor's
# /data/options.json and write the starter site into /config.
FROM scratch AS addon
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/dlcars /dlcars
# The notices of the code the binary embeds (LICENSE.md lists it).
COPY --from=build /src/LICENSE.md /licenses/LICENSE.md
COPY --from=build /src/internal/echarts/NOTICE.txt /licenses/charts-NOTICE.txt
COPY --from=build /src/internal/slider/NOTICE.txt /licenses/slider-NOTICE.txt
COPY --from=build /src/internal/render/static/OFL.txt /licenses/Antonio-OFL.txt
EXPOSE 8080
ENTRYPOINT ["/dlcars"]

# The standalone image (the default target): the same, as an unprivileged
# user. The site file is mounted in at run time (see decisions/0005).
FROM addon
USER 65534:65534
# The admin port: the Core, over HTTPS (decisions/0023).
EXPOSE 8443
