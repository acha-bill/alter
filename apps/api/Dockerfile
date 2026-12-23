# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/alter ./cmd/alter

# Static distroless: CA certificates, time zones and a non-root user, no shell.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/alter /alter
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/alter"]
CMD ["api"]
