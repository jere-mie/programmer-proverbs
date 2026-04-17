# programmer-proverbs

`programmer-proverbs` is a tiny Go REST API that serves programming proverbs from an embedded `proverbs.txt` file.

It uses only the Go standard library and builds to a single static binary.

## Versioning

The API starts at `0.1.0` and exposes version information in responses and via the CLI.

## Run

```bash
go run . -addr :8080
```

Print the binary version:

```bash
go run . -version
```

## Build

Build a static binary with the embedded data:

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o programmer-proverbs .
```

On Windows, use `programmer-proverbs.exe` as the output name.

## API

All responses are JSON.

Endpoints:

- `GET /` - service metadata and available endpoints
- `GET /version` - version metadata
- `GET /healthz` - health check
- `GET /api/v1/proverbs` - list proverbs, optionally with `?limit=` and `?offset=`
- `GET /api/v1/proverbs/{id}` - fetch a proverb by its line number / id
- `GET /api/v1/proverbs/random` - fetch a random proverb
- `GET /api/v1/proverbs/today` - fetch the proverb of the day

Example:

```bash
curl http://localhost:8080/api/v1/proverbs/1
```

## Release Workflow

The GitHub Action in `.github/workflows/release.yml` builds versioned binaries from tags like `v0.1.0` and publishes them as GitHub Releases.
