# docker-pg-dump

**This project is vibe-coded but is simple enough for verifying.**

A `postgres:18` image bundled with a tiny Go HTTP service that streams `pg_dump` output compressed with [zstd](https://github.com/klauspost/compress). Handy for one-shot database migrations between servers.

On startup, the service prints a **random download URL** to the container's stdout. Only the person watching the logs knows the URL, so the dump endpoint is protected by a per-run secret path.

## How it works

- Stage 1 builds a static Go binary (`pg-dump-server`) with `golang:alpine`.
- Stage 2 installs it into the official `postgres:18` image. A wrapper entrypoint launches the Go server in the background and `exec`s the original `docker-entrypoint.sh` in the foreground, so Postgres remains PID 1 and handles signals normally.
- When a request hits the secret path, the server runs `pg_dump -Fc --compress=0`, pipes the output through a zstd encoder, and streams it back to the client.

## Build

```sh
docker build -t pg-dump .
```

## Run

```sh
docker run --rm \
  -e POSTGRES_PASSWORD=secret \
  -e POSTGRES_DB=mydb \
  -p 5432:5432 \
  -p 8080:8080 \
  pg-dump
```

Watch the logs for a line like:

```
pg-dump-server: http://<host>:8080/AbCdEf...?db=mydb
```

Copy that path — it is regenerated every restart.

## Download a dump

From any machine that can reach port 8080:

```sh
curl -o mydb.dump.zst "http://<host>:8080/AbCdEf...?db=mydb"
```

## Restore on the target server

```sh
zstd -d mydb.dump.zst -o mydb.dump
pg_restore -h target-host -U postgres -d newdb mydb.dump
```

## Environment variables

| Variable            | Default    | Purpose                                                  |
| ------------------- | ---------- | -------------------------------------------------------- |
| `POSTGRES_USER`     | `postgres` | User passed to `pg_dump -U`                              |
| `POSTGRES_PASSWORD` | —          | Exported as `PGPASSWORD` for `pg_dump`; omit for trust   |
| `POSTGRES_DB`       | —          | Default `db` when the query parameter is missing         |
| `PG_DUMP_PORT`      | `8080`     | HTTP port the Go server listens on                       |

All standard `postgres:18` environment variables continue to work as usual.

## Notes

- The dump is streamed, so once response headers are sent a mid-stream `pg_dump` failure cannot change the HTTP status — always sanity-check the downloaded file (e.g. `pg_restore -l file.dump`).
- The `db` query parameter is validated against `^[A-Za-z0-9_][A-Za-z0-9_.\-]{0,62}$` as defense-in-depth, even though arguments are passed directly to `exec` (no shell).
- Any request to a path other than the random one returns 404.
