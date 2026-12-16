# check=skip=CopyIgnoredFile

# .dockerignore keeps only the sources, so COPY . . sends no keys.
# Cross-compile on the build machine for each target platform.
FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w" -o /out/stele-witness ./cmd/stele-witness
RUN mkdir /out/data

# Static binary, CA certificates, no shell, runs as uid 65532.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/stele-witness /usr/local/bin/stele-witness
# A named volume mounted here starts owned by the witness user.
COPY --from=build --chown=65532:65532 /out/data /data
WORKDIR /data
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["stele-witness"]
