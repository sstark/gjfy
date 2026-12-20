Examples for integrating gjfy with various startup systems
==========================================================

Examples provided for: systemd

Example configuration assumes that you have:

  - a system user account with the name "gjfy" and primary group "nogroup"
    (although you could of course choose totally different names
    for those)
  - a directory /usr/local/gjfy that is readable by the gjfy user
  - all required gjfy files installed into that directory

Installation for systemd
------------------------

Copy `init/systemd/gjfy.service` to `/etc/systemd/system`. Change as necessary.
Run `systemctl enable gjfy` and `systemctl start gjfy`. To watch the logs run `journalctl -u gjfy`

The example listens on localhost only, for a reverse proxy providing https in
front of it (see the main README). Set `--urlbase` to the public URL.

It also enables the admin socket at `/run/gjfy/admin.sock`, in the directory
systemd creates because of `RuntimeDirectory=gjfy`. Use it as the gjfy user,
e. g. to keep the secrets over a restart:

    data=$(sudo -u gjfy /usr/local/gjfy/gjfy db export)
    systemctl restart gjfy
    printf '%s' "$data" | sudo -u gjfy /usr/local/gjfy/gjfy db import

To manage users, run `gjfy token` as a user that may write auth.db. The server
picks up the changes by itself:

    sudo /usr/local/gjfy/gjfy token add --auth-db /usr/local/gjfy/auth.db alice@example.org
