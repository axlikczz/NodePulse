<div align="center">

<img src="web/app/icon.svg" width="96" alt="">

# NodePulse

### Servers, containers, websites and Minecraft on one timeline

Self-hosted monitoring you start with a single command.<br>
When something goes down, it messages you on Discord or Telegram.

<a href="https://github.com/axlikczz/NodePulse/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/axlikczz/NodePulse/ci.yml?branch=main&style=flat-square&label=CI" alt="CI"></a>
<img src="https://img.shields.io/badge/Go-server%20and%20agent-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go server and agent">
<img src="https://img.shields.io/badge/Next.js-dashboard-000000?style=flat-square&logo=nextdotjs&logoColor=white" alt="Next.js dashboard">
<img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Compose">
<a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-3DA639?style=flat-square&logo=opensourceinitiative&logoColor=white" alt="licence MIT"></a>

**[🚀 Quick start](#-quick-start)** &nbsp;•&nbsp; **[✨ Features](#-features)** &nbsp;•&nbsp; **[📸 Screenshots](#-screenshots)** &nbsp;•&nbsp; **[➕ Add a server](#-add-another-server)** &nbsp;•&nbsp; **[🔒 Security](#-security)**

<br>

<img src="docs/prehled.jpg" alt="Overview of servers and monitors on a shared timeline, with a certificate that expires soon at the top">

<sub>Screenshots of the running app with sample data.</sub>

</div>

The waves in the background are not decoration: each one is the real CPU load of one of your servers.
All rows share the same time axis, so you can see right away whether a website went down when its server ran out of power.

> [!NOTE]
> The dashboard, status page and alert messages are in **Czech**. This documentation shows the Czech button names with an English translation.

## 🚀 Quick start

Run one command in a terminal on Ubuntu or Debian.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh
```

**Open [localhost:8091](http://localhost:8091)** and sign in as `admin`. A random password is printed in the terminal when the installation finishes. Save it.

The [installer](install.sh) adds Docker, Compose, Buildx and other dependencies if they are missing, downloads the source to `~/nodepulse`, builds the server and the agent, and checks that they start. You need an internet connection, `curl`, and administrator rights to install packages. The first run may ask for your sudo password.

> The agent has access to the Docker socket and the host's files. If you only want the dashboard, replace the last `sh` in the command with `NODEPULSE_AGENT=false sh`.

<details>
<summary><b>🌍 Access over a public IP</b></summary>
<br>

On a new VPS, or with an existing installation made by this script, run one command as the same user.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh -s -- --public
```

Open `http://PUBLIC_IP:8091`. The script first checks that an admin account exists, then exposes the port on all IPv4 interfaces. Your password and data are kept. Your VPS provider must allow inbound TCP port 8091. Behind a router you need port forwarding.

> HTTP sends the password and session unencrypted. For permanent use, set up HTTPS and switch back to local mode.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh -s -- --local
```

**In local mode** port 8091 is reachable only on the machine itself. From your computer, open a tunnel with `ssh -L 8091:127.0.0.1:8091 user@server`. For a permanent public address, set up HTTPS (see "Own domain and HTTPS" below).

</details>

<details>
<summary><b>🔐 Own domain and HTTPS</b></summary>
<br>

Add the [Nginx configuration](deploy/nginx-location.conf) to a `server` block with a valid certificate for your domain. It expects the automatic installation on port 8091; for a manual installation change the port in `proxy_pass` to **8080**. Check the configuration with `nginx -t` before reloading. Sign in through the public HTTPS address so that the install command for other servers uses it too.

</details>

<details>
<summary><b>🛠️ Manual start from source</b></summary>
<br>

You need [Docker](https://docs.docker.com/get-docker/) with Compose. Download this repository and run in its folder:

```bash
docker compose up -d --build
```

Open <http://localhost:8080> and create the admin account. The first completed registration creates the only admin account. Finish it locally before you expose the service.

The machine NodePulse runs on appears in the overview as "Tento server" ("This server").

> On macOS and Windows, Docker runs in a virtual machine, so "Tento server" shows that machine, not your computer.

</details>

## ✨ Features

| | Feature |
|:--|:--|
| 📊 **Overview** | Search by name, host or address and filter by state, problems are always on top |
| 🖥️ **Servers** | Live CPU, memory, disks, network and temperature, up to 30 days of history |
| 🐳 **Docker** | State, CPU and RAM of containers; start, stop and restart once you enable it |
| 🌐 **Websites and APIs** | Status code, expected text on the page and response time |
| ⛏️ **Minecraft** | Availability, latency and player count (Java Edition) |
| 🔔 **Alerts** | Discord and Telegram: outage, recovery, full disk and expiring certificate |
| 💾 **Full disk** | A warning when a server is running out of space |
| 🔏 **Certificates** | A warning before a certificate expires |
| 📣 **Status pages** | A public address for customers or players, without internal addresses |
| 📁 **Incidents** | CSV export of events with UTC times |
| 📱 **Devices** | Works on desktop and phone, agent also for Raspberry Pi |

## 📸 Screenshots

<table>
<tr>
<td width="68%"><img src="docs/server.jpg" alt="Server detail with CPU, memory, network and temperature charts"></td>
<td rowspan="2"><img src="docs/mobil.jpg" alt="Overview on a phone"></td>
</tr>
<tr>
<td><img src="docs/kontejnery.jpg" alt="Container list with restart and stop buttons"></td>
</tr>
</table>

<img src="docs/status.jpg" alt="Public status page with 90-day uptime">

## ➕ Add another server

1. In the overview click **Přidat server** ("Add server") and name it.
2. Copy the command shown and run it on the new server. It looks like this:

   ```bash
   curl -fsSL https://monitor.example.org/install.sh | sudo sh -s -- --server https://monitor.example.org --token TOKEN
   ```

3. The server appears in the overview within a few seconds.

The agent needs Linux with systemd and an amd64, arm64 or armv7 processor. It connects to NodePulse on its own, so you open no ports on the monitored server.

To control containers from the dashboard as well, add `--docker-control` to the end of the command.

<details>
<summary><b>🍓 Raspberry Pi</b></summary>
<br>

The steps are the same. The script detects 32-bit and 64-bit systems. ARMv7 and newer models are supported: **Pi 2, 3, 4, 5 and Zero 2 W**. The first Pi and the original Zero (ARMv6) do not work.

</details>

<details>
<summary><b>🗑️ Remove the agent</b></summary>
<br>

```bash
sudo systemctl disable --now nodepulse-agent && sudo rm -f /usr/local/bin/nodepulse-agent /etc/nodepulse-agent.env /etc/systemd/system/nodepulse-agent.service
```

</details>

## 🔔 Alerts

In the **Upozornění** ("Alerts") section, add a channel and send a test message.

- **Discord:** in the channel settings open *Integrations → Webhooks*, create a webhook and paste its URL.
- **Telegram:** create a bot with [@BotFather](https://t.me/BotFather) and enter its token and the chat ID. Send the bot a message first, otherwise it cannot write to you.

For each monitor you choose after how many failed attempts an outage is reported.

## ⚙️ Configuration

Everything is optional. Copy `.env.example` to `.env`, edit it and run `docker compose up -d` again.

| Variable | Default | Meaning |
|---|---|---|
| `NODEPULSE_BIND` | `127.0.0.1` | Address Docker publishes the port on |
| `NODEPULSE_PORT` | `8080` | Dashboard port |
| `TZ` | `Europe/Prague` | Time zone for alerts and daily uptime |
| `NODEPULSE_RETENTION_DAYS` | `30` | Days of detailed history to keep |
| `NODEPULSE_OFFLINE_AFTER` | `30` | Seconds of silence before a server is offline |
| `NODEPULSE_DISK_LIMIT` | `90` | Disk usage percentage that triggers an alert, `0` turns it off |
| `NODEPULSE_DOCKER_CONTROL` | `false` | Container control on this machine |
| `POSTGRES_PASSWORD` | | Database password, PostgreSQL only |

<details>
<summary><b>🐘 PostgreSQL instead of SQLite</b></summary>
<br>

The default SQLite needs no configuration. For PostgreSQL, set a password made of letters and digits in `.env` and run:

```bash
docker compose -f compose.yaml -f compose.postgres.yaml up -d --build
```

Data is not moved between databases.

</details>

## 🧰 Managing the installation

Run these commands in `~/nodepulse`. Use `sudo` if Docker requires administrator rights.

| Task | Command |
|---|---|
| Check status | `docker compose ps` |
| Follow logs | `docker compose logs -f --tail 50` |
| Restart | `docker compose restart` |
| Stop | `docker compose stop` |
| Start again | `docker compose up -d` |

<details>
<summary><b>⬆️ Update</b></summary>
<br>

Downloads the new version into the same folder and rebuilds it. Settings, account and history are kept.

```bash
cd ~/nodepulse && curl -fsSL https://codeload.github.com/axlikczz/NodePulse/tar.gz/refs/heads/main | tar -xz --strip-components=1 && docker compose up -d --build
```

The installer does not overwrite an existing installation. The database is stored in a Docker volume. `docker compose down -v` deletes the data too.

</details>

## 🔒 Security

- **Container control is off** until you enable it yourself.
- **The agent in Compose has access to the Docker socket** and reads the host's disk. Access to the socket equals administrator rights. If you do not want that, delete the `agent` service from `compose.yaml`.
- **Expose it to the internet only over HTTPS.** Put a reverse proxy such as Caddy in front of NodePulse, one that forwards the `Host` header and supports WebSocket.
- The database stores hashes of passwords and agent tokens. The local agent reads its token from the shared `token` volume. Webhook URLs and bot tokens are readable in the database, so protect your backups.

## 🧩 How it works

```mermaid
flowchart LR
  A[Agent on a server] -- WebSocket --> S
  P[Agent on a Raspberry Pi] -- WebSocket --> S
  S[NodePulse] -- checks --> W[Websites, certificates, Minecraft]
  S --> D[(SQLite or PostgreSQL)]
  S -- live data --> B[Dashboard and status pages]
  S -- alerts --> N[Discord and Telegram]
```

The server and the agent are written in Go. The dashboard uses Next.js and Tailwind and is served directly by the server, so a single container runs.

| Folder | Contents |
|---|---|
| `cmd/` | Entry points of the server and the agent |
| `internal/` | Data collection, checks, alerts, database and API |
| `web/` | Dashboard and status pages |
| `deploy/` | Agent install script |

Run the tests without installing Go:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.26 go test ./...
```

On every push and pull request, GitHub Actions checks Go, SQLite, PostgreSQL, TypeScript, the dashboard build and server startup. Set `TEST_POSTGRES_URL` only to an empty test database, because the tests delete its contents.

## 📄 License

[MIT](LICENSE)
