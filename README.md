![gjfy](https://raw.githubusercontent.com/sstark/gjfy/master/fileio/logo.png)

one time link server
====================

> [!WARNING]
> Changes in development (master) version:

- Next release 2.0 will be reworked in several ways. Main visible change is
that more functionality will be added to the gjfy binary itself, e. g. posting
secrets. Other additions are planned.
- A recent go release is needed to build.
- Existing functionality has been moved into `server` subcommand. Just use
`gjfy server` wherever you called just `gjfy` before
- Flags have been changed to be posix compatible (-> `--` instead of `-`). Just
add another `-` in front of every option. You may now use short options too,
see help.
- You should be able to build and use the master branch if you follow above
notes, but it has not been tested a lot yet.

What does it do?
----------------

gjfy is a single binary, standalone web server with only one purpose: Create
links that automatically disappear once clicked. On first click it will show a
"secret", for instance a password that somebody wants to send to someone.

The idea is that if the original receiver finds the link invalid, they know
that the secret was intercepted by a third party and the sender can reset the
password. This does not protect against eavesdropping attacks, for this you
need a TLS connection, provided by a reverse proxy in front of gjfy.

There is no persistency: If the server process ends, all secrets are gone.

Please be careful: Using a tool like gjfy is only advised when all other
options are even less secure (mail, e-mail, phone). In any case, if you send a
password, the receiver should be told to change it as soon as possible.

What makes it different?
------------------------

There are other tools available that do similar things. However, usually those
involve installing lots of dependencies or web frameworks and often require
setting up a database. Some of them are even offering a hosted service, so
you would be handing your secrets to a third party.

Gjfy does not need any of this: it is a completely self-contained and
on-premise system.

Probably the most notable difference is that secrets are only kept in memory.
They are never written into a database or a file. So it can never happen that,
because of a program bug or sysadmin mistake, the secrets are left on the disk.
However, it is possible that the operating system will write part of the
program memory into swap temporarily, which is not easy to avoid.

The author believes that tools like this should not load assets from external
sources and also that no javascript should be used. Gjfy will never do that and
instead try to be as simple and privacy respecting as possible.


Features
--------

  - Everything in a single binary
  - No web server or application server needed
  - No database needed
  - No persistence
  - No javascript
  - Simple json API and command line client
  - Simple html user interface
  - The CSS styling, logo and user message can be customised
  - Simple token based authentication
  - Email notification

Building
--------

A precompiled binary is provided with each release. It is also easy to build
gjfy yourself, in case you prefer that:

If you do not have a go environment installed already, install it from your
linux distribution repository (e. g. `apt-get install golang-go`) or download
it from the [go home page](https://golang.org/dl/).

Download the code and run `make`, it will create a single binary file for
easy deployment.

Installation
------------

Create a directory, e. g. `/usr/local/gjfy`. Then copy the following files to it:

  - gjfy (the binary you just built)<sup>1</sup>
  - auth.db

For integration into the various system management environments like upstart or
systemd, check the init/ subdirectory for examples.

For docker, check the docker/ subdirectory. It contains an alpine based image
and an example running gjfy behind an nginx reverse proxy.

<sup>1</sup>If you installed a version <=1.2 using `go get`, the binary will be
located at `$GOPATH/bin/gjfy`, while the rest of the files will be under
`$GOPATH/src/github.com/sstark/gjfy`

Running
-------

### Subcommand `server`

Choose the IP address and port gjfy listens on with the `--listen` parameter.

Examples:

    gjfy server --listen '0.0.0.0:1234'    # listen on all IPv4 addresses
    gjfy server --listen '[::1]:4123'      # listen on localhost, IPv6 only
    gjfy server --listen ':6234'           # listen on all addresses, IPv4 and IPv6

gjfy itself only speaks plain http. Run it behind a reverse proxy (e. g.
nginx, Apache, Caddy or HAProxy) that provides https with a proper
certificate, and let gjfy listen on localhost only:

    gjfy server --listen '127.0.0.1:9154' --urlbase 'https://gjfy.example.org'

`--urlbase` tells gjfy its name as seen by users of the service. It is used
for the links gjfy hands out, so with a reverse proxy you need to set it.
Without it, links point to `http://localhost:<port>`.

A minimal nginx configuration could look like this:

    server {
        listen 443 ssl;
        server_name gjfy.example.org;
        # ssl_certificate and ssl_certificate_key ...

        location / {
            proxy_pass http://127.0.0.1:9154;
            proxy_set_header X-Real-IP $remote_addr;
        }
    }

The `X-Real-IP` (or `X-Forwarded-For`) header lets gjfy log the address of
the client instead of the proxy. A complete example using docker compose is in
the docker/ subdirectory.

Use `gjfy server --help` for help.

### Subcommand `secret`

`gjfy secret add` adds a secret and prints its one time link. The secret is
read from stdin, or asked for without echo if stdin is a terminal. It is never
taken from the command line, where other users could see it in the process
list.

To add a secret to a gjfy server over the network, give its URL and an auth
token from `auth.db`, either in the environment variable `GJFY_TOKEN` or in a
file:

    export GJFY_TOKEN=g4uhg3iu4h5i3u4
    echo -n 'someSecret' | gjfy secret add --url https://gjfy.example.org --max-clicks 2
    gjfy secret add --url https://gjfy.example.org --token-file ~/.gjfy-token

`GJFY_URL` can be set instead of `--url`. gjfy warns if the URL is plain
`http://` to another host, since the token and the secret would then cross the
network unencrypted.

Without `--url` or `GJFY_URL`, the secret is added through the admin socket
of the gjfy server on the same host (see the `db` subcommand below). This
needs no auth token and no network connection, so it also works without TLS,
and is handy for testing:

    gjfy secret add --valid-for 3

Such secrets have no owner, so no click notification is sent, unless you give
an address with `--email`.

### Subcommand `db`

Secrets only live in the memory of the server process, so they are lost when
gjfy is restarted. To keep them, move them to the new process with `gjfy db
export` and `gjfy db import`.

These commands talk to the running server through an admin socket, which is
off by default. Enable it with:

    gjfy server --enable-admin-socket

The socket is created at `/run/gjfy/admin.sock`, which the `db` and `secret`
subcommands use by default. To put it somewhere else, give the server and the
subcommands `--admin-socket-path <path>`. The directory must exist and be
writable by the user gjfy runs as. With systemd, `RuntimeDirectory=gjfy` in the
unit provides `/run/gjfy`.

The socket is created so that only the user gjfy runs as can use it, so run
the db and secret commands as that user (or as root). It is never reachable
over the network.

The export contains all secrets in plain text, so better not write it to
disk. For example, keep it in a shell variable while restarting:

    data=$(gjfy db export)
    systemctl restart gjfy
    printf '%s' "$data" | gjfy db import

Imported secrets keep their click counts and their original expiry date.
Expired or used up secrets, and secrets that already exist on the server,
are skipped. Exporting does not count as a click and sends no notification.

> [!WARNING]
> An export is a snapshot. A server only knows which secrets were used up
> while it was running, or from the exports it imported. If you import an
> older export into a freshly started server, secrets that were used up since
> that export was taken become available again, with the clicks they had
> left at that time.
>
> This is what you want when restoring a backup, but it also means that a
> one time link can work again after it was used. So always import the most
> recent export, and do not keep exports around longer than needed.

### Subcommand `token`

`gjfy token` manages the users in `auth.db` (see Authentication below):

    gjfy token add alice@example.org      # prints the new token
    gjfy token reset alice@example.org    # replaces the token, prints the new one
    gjfy token delete alice@example.org
    gjfy token list                       # shows the users, not their tokens

A running gjfy server picks up the changes by itself. Without `--auth-db
<path>`, the file is looked up like `gjfy server` does: in the current
directory, then in `/etc/gjfy`. So run the commands from the working directory
of the server, or give the path. `--auth-db` with a file that does not exist
yet creates it for `token add`.

The file is changed in place, so it keeps its owner and permissions. Run the
commands as a user that may write it.

### Subcommand `completion`

Use the completion subcommand to generate completion code for one if these shells: bash, fish, powershell, zsh.

E. g. for bash or zsh you can use it by putting something like this in your
shell startup:

```sh
source <(gjfy completion zsh)
```

Options
-------

Custom CSS styling can by applied by placing a file "custom.css" in either
`/etc/gjfy/custom.css` or `$PWD/custom.css`.

An authentication token database should placed in either `/etc/gjfy/auth.db` or
`$PWD/auth.db`. An example file is distributed with the software. New secrets
can only be created with a valid auth token in the POST request.

The logo.png can be replaced by a custom logo if needed. (It must be png)

You may create a file `userMessageView.txt` that will contain the message the
user sees when clicking on the link. It will replace the default message. HTML
can not be used.

`$PWD/<file>` will take precedence over `/etc/gjfy/<file>` for above options.

Changes to auth.db take effect by themselves, gjfy reads the file again when
its content has changed. To trigger reloading of logo.png, custom.css or
userMessageView.txt you can send SIGHUP to the gjfy process, which also
reloads auth.db.

Authentication
--------------

gjfy has a very simple authentication model. Requests that add tokens are
required to carry an *auth_token* in their json data. This *auth_token* is
looked up in the file `auth.db` and the corresponding email address used for
further processing and notification. If gjfy does not find the provided
auth_token, it will reject the request.

Authentication is only for adding new secrets. It does not give access to the
secrets itself.

This authentication model has some downsides and should probably be replaced by
something better. For now just keep in mind that every user in auth.db needs to
have an individual auth_token, because it is used to identify the "user".

To add an account to `auth.db`, use `gjfy token add` (see above), or edit it
using your favorite editor and add a section to the json list that is
contained in it, like this:

    {
        "token": "thesecretauthtoken",
        "email": "test@example.org"
    }

gjfy notices the change by itself the next time somebody creates a secret,
no restart or signal is needed. In the logfile you will be informed about
success or failure. If the changed file is invalid, gjfy keeps using the
previous tokens until the file is fixed. If auth.db is removed, no tokens are
accepted anymore.

When auth.db is mounted into a docker container as a single file, edit it in
place. Editors that save by writing a new file and renaming it replace the
file on the host, but the container keeps seeing the old one.

Usage
-----

New secrets can be created with `gjfy secret add` (see above), which uses the
json API, or with any other client of the API. A basic request looks like
this:

    {"auth_token":"g4uhg3iu4h5i3u4","secret":"someSecret"}

By sending this to `/api/v1/new` you create a new URL which is a hash over that
json structure. The reply from the server will tell you this link in both, a
user friendly version and in an API version. Invocation of that link will
immediately lead to deletion of the secret in the server. However, there is an
exception: you can post a `"max_clicks":n` variable along with the json and it
will allow up to `n` clicks.

The authentication token sent with the request will not be stored in the
server. Instead, the associated email address will be stored with the secret,
so it can be used for email notifications (see below).

A timeout can be set by including `"valid_for":n` in the request. The secret
will become invalid after n days, even if not clicked. The default timeout is 7
days, the maximum is 365 days.

Only the fields `auth_token`, `secret`, `max_clicks` and `valid_for` are
accepted. Requests with other fields, an empty secret or out of range values
are rejected.

Email notifications
-------------------

To get notified if somebody uses the one time link, add the `--notify` flag to
the gjfy command line. gjfy will use the email address associated with the
authentication token that was used when the secret was generated.

This requires that the email sub system of the server where gjfy is running is
configured properly. In principle, if it is possible to send an email using the
`mail` command as the gjfy user, email notifications from gjfy should also
work.

By default, email notification is not enabled.

gjfy-post
---------

gjfy-post is a demonstration client using bash, curl and jq. It is replaced by
`gjfy secret add` and will be removed in a future release.

    usage: ./gjfy-post <authtoken> <secret> [maxclicks]

Required arguments are authtoken and the secret itself. Please note that
providing the secret this way makes it readable in the system process listing!

The client can be downloaded from the running server by using the URL

    /gjfy-post

Which is also linked from the root page ("/").

You can change the default URL for gjfy-post by setting the environment
variable `GJFY_POSTURL`. If you downloaded gify-post via the URL, it will
have the correct URL already configured in the script.

FAQ
---

Q: How do you pronounce gjfy?

A: It is pronounced like "jiffy".
