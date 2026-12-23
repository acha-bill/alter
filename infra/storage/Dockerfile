# MinIO publishes community releases as source only, so this builds the last
# release the way its README recommends. The first build takes a few minutes;
# later builds use the layer cache.
FROM golang:1.27-alpine AS build
ENV CGO_ENABLED=0
RUN go install -p 3 -trimpath -ldflags='-s -w' github.com/minio/minio@RELEASE.2025-10-15T17-29-55Z

FROM alpine:3
RUN adduser -D -u 10001 minio && mkdir -p /data && chown minio /data
COPY --from=build /go/bin/minio /usr/local/bin/minio
COPY entrypoint.sh /entrypoint.sh
USER minio
VOLUME /data
EXPOSE 9000
ENTRYPOINT ["sh", "/entrypoint.sh"]
