# Build the pinned MinIO release from source.
# Upstream no longer publishes prebuilt community images
# (docker.io/minio/minio returns 404; see coze-dev/coze-loop#729),
# so the image is built here instead of pulled. The resulting binary is
# the same pinned release (RELEASE.2025-06-13T11-33-47Z) the compose file
# used before, and the existing bootstrap/entrypoint/healthcheck scripts
# that invoke `minio` from PATH work unchanged.
FROM golang:1.25-bookworm AS build
RUN go install github.com/minio/minio@RELEASE.2025-06-13T11-33-47Z

FROM debian:bookworm-slim
COPY --from=build /go/bin/minio /usr/local/bin/minio
ENTRYPOINT ["minio"]
