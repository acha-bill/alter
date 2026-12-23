# Alter API

Run these commands from this directory with Go 1.22 or newer. No database or credentials are required.

```sh
go test ./...
go run .
```

The API listens on port 8080 by default. Use `PORT=8081 go run .` to select a different port. Stop the server with Ctrl+C.

From another terminal, check the running service.

```sh
curl -i http://localhost:8080/health
curl -i http://localhost:8080/unknown
```

Expect HTTP 200 with `{"status":"ok"}` for the health check and HTTP 404 for the unknown route. The health check measures process availability only.
