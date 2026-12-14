# 0016. Squelch installs system-wide: the container or `squelch setup`

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
The project standard (section 7) asks for an install with one command and no
admin rights, where the platform allows it: a per-user script, package or
bundle, checked afterwards where users look for the app.

Squelch is a server, not a desktop app. It runs unattended, receives calls from
radio recorders on the network, and serves browsers and other listeners. It has
two installs today, and both need admin rights:

- **The container image** (`docker-compose.yml`), the main one, which needs
  Docker.
- **`squelch setup`**, which copies the binary to `/usr/local/bin`, writes the
  config to `/etc/squelch`, keeps data in `/var/lib/squelch` (the macOS and
  Windows equivalents on those systems), and installs and starts a system
  service, run with `sudo` or as Administrator.

Running the binary directly (`./squelch`) needs no admin rights, but it's no
install: nothing starts it again after a reboot.

## Decision
The container and the system-wide `squelch setup` stay Squelch's supported
installs. There is no per-user install, and section 7's no-admin rule is
recorded as not applying to Squelch. A test run (`SQUELCH_CONFIG_DIR`) still
refuses `setup`, `upgrade` and `--service`, as section 7 requires.

## Consequences
An install keeps running after a reboot and without anyone logged in, which is
what a server needs, and there is one install layout to document and support.
The cost: installing needs admin rights or Docker. Someone who has neither can
still run the binary in the foreground, with no service.

## Alternatives considered
- **`squelch setup --user`**: the binary in `~/.local/bin`, config and data
  under `~/.config` and `~/.local/share`, and a per-user service (systemd
  `--user`, a macOS LaunchAgent). It would meet the rule as written, and the
  service library Squelch already uses supports it. Rejected for now: on Linux
  a user service stops at logout unless lingering is turned on, which is itself
  an admin step, and it would add a second install layout to document and
  support, for a server that rarely runs under a personal account.
