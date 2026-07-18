# termgo

A tiny, ephemeral file-sharing server. Send bytes to a raw TCP port, get back an HTTP link. No accounts, no UI upload form — just `nc` and `curl`.

- Uploads are capped at **10 MB** (the exact size sent is what gets stored, nothing is padded).
- Files are deleted automatically after **24 hours**.
- Visiting the server root in a browser shows a self-documenting homepage with copy-pasteable examples.

## Quick start

### Locally

```sh
go run .
```

This starts:
- an HTTP server on `:8080` (serves the homepage on `/` and uploaded files on `/<slug>`)
- a TCP server on `:9999` (accepts raw uploads)

### With Docker

```sh
docker compose up -d
```

Uploaded files are persisted to `./data` on the host.

## Usage

Upload a file:

```sh
nc localhost 9999 < file.txt
# -> http://localhost:8080/aB3xZ
```

or pipe into it:

```sh
cat file.txt | nc localhost 9999
echo "hello world" | nc localhost 9999
```

Download it back:

```sh
curl http://localhost:8080/aB3xZ -o file.txt
# or print it to stdout
curl http://localhost:8080/aB3xZ
```

Or just open `http://localhost:8080/aB3xZ` in a browser.

## Configuration

All configuration is via environment variables; every value has a sane default so the server runs out of the box with none set.

| Variable      | Default     | Description                                   |
|---------------|-------------|------------------------------------------------|
| `DATA_DIR`    | `data`      | Directory where uploaded files are stored       |
| `DOMAIN_NAME` | `localhost` | Hostname used to build the links returned to clients |
| `HTTP_PORT`   | `8080`      | Port for the HTTP server                        |
| `TCP_PORT`    | `9999`      | Port for the TCP upload server                  |

When running behind a real domain (e.g. in Docker on a public host), set `DOMAIN_NAME` so the links returned by the server are correct.

## License

MIT — see [LICENSE](LICENSE).
