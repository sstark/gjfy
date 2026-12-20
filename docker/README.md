Docker examples for gjfy
========================

Use these files as a basis for your own setups. All commands are run from
this `docker` directory.

Image
-----

The Dockerfile builds gjfy from source into a small alpine image. The build
context is the repository root:

    docker build -f Dockerfile --build-arg VERSION=$(git describe --match='v*' --tags) -t gjfy ..

gjfy runs as the unprivileged user `gjfy` (uid 100). It reads `auth.db` from
`/etc/gjfy`, which is empty in the image, so mount your own. It must be
readable by uid 100:

    docker run -d --name gjfy -p 127.0.0.1:9154:9154 \
        -v "$PWD/auth.db:/etc/gjfy/auth.db" gjfy

Create `auth.db` before starting the container. If the file does not exist,
docker creates an empty directory in its place, owned by root. An empty list
`[]` will do, users can be added later.

The mount is writable, so users can be managed with `gjfy token` in the
container, as root. gjfy itself runs as uid 100 and can not change the file.
The running server picks up the changes by itself:

    docker exec --user root gjfy gjfy token add alice@example.org

If you mount `auth.db` read-only, change it on the host instead, in place:
editors that save by renaming a new file over the old one are not seen by
the container.

By default the container starts `gjfy server --enable-admin-socket`, with
the admin socket at its default path `/run/gjfy/admin.sock`. To pass other
options, give the whole command:

    docker run -d -p 127.0.0.1:9154:9154 gjfy server --enable-admin-socket --urlbase https://gjfy.example.org

Email notifications (`--notify`) do not work with this image, as it contains
no `mail` command.

With nginx as reverse proxy
---------------------------

gjfy has no TLS support of its own. `compose.yaml` runs it behind nginx,
which provides https and redirects http to https. gjfy itself is not
published, it is only reachable through nginx.

1. Create `auth.db`, e. g. as an empty list `echo '[]' > auth.db`, and add
   users with `gjfy token add` once the stack runs (see below). Do not use the
   example tokens from the repository.

2. Put the certificate and its key into `certs/fullchain.pem` and
   `certs/privkey.pem`. For testing, a self-signed certificate will do:

       mkdir -p certs
       docker run --rm --user "$(id -u):$(id -g)" -v "$PWD/certs:/certs" alpine/openssl \
           req -x509 -newkey rsa:2048 -nodes -days 30 -subj /CN=localhost \
           -keyout /certs/privkey.pem -out /certs/fullchain.pem

3. Set the public URL of the service and start it:

       export GJFY_URLBASE=https://gjfy.example.org
       docker compose up -d --build

   Without `GJFY_URLBASE`, links point to `https://localhost`.

The ports and the paths of `auth.db` and `certs` can be changed with the
environment variables `GJFY_HTTP_PORT`, `GJFY_HTTPS_PORT`, `GJFY_AUTH_DB` and
`GJFY_CERTS`.

The nginx configuration is in `nginx/gjfy.conf`. It passes the client
address in `X-Real-IP`, so gjfy logs it instead of the address of the proxy.

Users are managed the same way:

    docker compose exec --user root gjfy gjfy token add alice@example.org

Secrets can be added on the docker host through the admin socket, which
needs no auth token:

    echo -n 'someSecret' | docker compose exec -T gjfy gjfy secret add

To keep the secrets when recreating the gjfy container:

    data=$(docker compose exec -T gjfy gjfy db export)
    docker compose up -d --force-recreate gjfy
    printf '%s' "$data" | docker compose exec -T gjfy gjfy db import

Testing
-------

`smoke-test.sh` builds the image, starts the nginx example with a throwaway
`auth.db` and self-signed certificate, and checks it from the outside. It
leaves your own `auth.db` and `certs` alone. CI runs it on every push. To run
it locally on other ports than 80 and 443:

    GJFY_HTTP_PORT=18080 GJFY_HTTPS_PORT=18443 ./smoke-test.sh
