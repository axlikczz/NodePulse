<div align="center">

<img src="web/app/icon.svg" width="96" alt="">

# NodePulse

### Servery, kontejnery, weby a Minecraft na jedné časové ose

Monitoring, který si spustíte u sebe jedním příkazem.<br>
Když něco spadne, napíše vám na Discord nebo Telegram.

<a href="https://github.com/axlikczz/NodePulse/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/axlikczz/NodePulse/ci.yml?branch=main&style=flat-square&label=CI" alt="CI"></a>
<img src="https://img.shields.io/badge/Go-server%20a%20agent-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go server%20a%20agent">
<img src="https://img.shields.io/badge/Next.js-dashboard-000000?style=flat-square&logo=nextdotjs&logoColor=white" alt="Next.js dashboard">
<img src="https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker&logoColor=white" alt="Docker Compose">
<a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-3DA639?style=flat-square&logo=opensourceinitiative&logoColor=white" alt="licence MIT"></a>

**[🚀 Spuštění](#-spuštění)** &nbsp;•&nbsp; **[✨ Funkce](#-co-umí)** &nbsp;•&nbsp; **[📸 Ukázky](#-ukázky)** &nbsp;•&nbsp; **[➕ Další server](#-přidání-dalšího-serveru)** &nbsp;•&nbsp; **[🔒 Bezpečnost](#-bezpečnost)**

<br>

<img src="docs/prehled.jpg" alt="Přehled serverů a monitorů na společné časové ose, nahoře certifikát, který brzy vyprší">

<sub>Snímky jsou z běžící aplikace s ukázkovými daty.</sub>

</div>

Vlny v pozadí nejsou ozdoba: každá je skutečná zátěž procesoru jednoho z vašich serverů.
Všechny řádky sdílejí stejný čas, takže hned vidíte, jestli web spadl ve chvíli, kdy serveru došel výkon.

## 🚀 Spuštění

Na Ubuntu nebo Debianu spusťte v terminálu jeden příkaz.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh
```

**Otevřete [localhost:8091](http://localhost:8091)** a přihlaste se jako `admin`. Náhodné heslo se zobrazí v terminálu po dokončení instalace. Uložte si ho.

[Instalátor](install.sh) doplní chybějící Docker, Compose, Buildx a další závislosti, stáhne zdrojový kód do `~/nodepulse`, sestaví server i agenta a ověří jejich spuštění. Potřebujete internet, `curl` a pro instalaci balíčků práva správce. Při prvním spuštění může systém požádat o heslo k sudo.

> Agent má přístup k Docker socketu i souborům hostitele. Pokud chcete jen dashboard, nahraďte poslední `sh` v příkazu výrazem `NODEPULSE_AGENT=false sh`.

<details>
<summary><b>🌍 Přístup přes veřejnou IP</b></summary>
<br>

Na novém VPS i u stávající instalace z tohoto skriptu použijte pod stejným uživatelem jeden příkaz.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh -s -- --public
```

Otevřete `http://VEREJNA_IP:8091`. Skript nejprve ověří, že existuje správce, a potom zpřístupní port na všech IPv4 rozhraních. Stávající heslo i data zůstanou zachované. U poskytovatele VPS musí být povolený příchozí TCP port 8091. Za routerem je potřeba přesměrování portu.

> HTTP přenáší heslo i relaci bez šifrování. Pro trvalý provoz použijte HTTPS a vraťte server do místního režimu.

```sh
curl -fsSL https://node4.axhost.eu/setup.sh | sh -s -- --local
```

**V místním režimu** je port 8091 dostupný jen lokálně. Z vlastního počítače otevřete tunel příkazem `ssh -L 8091:127.0.0.1:8091 uzivatel@server`. Pro trvalou veřejnou adresu nastavte HTTPS (viz „Vlastní doména a HTTPS“ níže).

</details>

<details>
<summary><b>🔐 Vlastní doména a HTTPS</b></summary>
<br>

Vložte [konfiguraci Nginx](deploy/nginx-location.conf) do bloku `server` s platným certifikátem pro svou doménu. Počítá s automatickou instalací na portu 8091, u ruční instalace změňte port v `proxy_pass` na **8080**. Před načtením změn ověřte konfiguraci pomocí `nginx -t`. Přihlaste se přes veřejnou HTTPS adresu, aby ji používal i instalační příkaz pro další servery.

</details>

<details>
<summary><b>🛠️ Ruční spuštění ze zdrojového kódu</b></summary>
<br>

Potřebujete [Docker](https://docs.docker.com/get-docker/) s Compose. Stáhněte si tento repozitář a v jeho složce spusťte:

```bash
docker compose up -d --build
```

Otevřete <http://localhost:8080> a založte si účet správce. První dokončená registrace vytvoří jediný účet správce. Před zveřejněním služby dokončete registraci lokálně.

Počítač, na kterém NodePulse běží, se v přehledu objeví sám jako „Tento server“.

> Na macOS a Windows běží Docker ve virtuálním stroji. „Tento server“ proto ukazuje ten, ne samotný počítač.

</details>

## ✨ Co umí

| | Co umí |
|:--|:--|
| 📊 **Přehled** | Vyhledávání podle názvu, hostitele nebo adresy a filtrování podle stavu, problémy jsou vždy nahoře |
| 🖥️ **Servery** | Procesor, paměť, disky, síť a teplota živě, historie až 30 dní |
| 🐳 **Docker** | Stav, CPU a RAM kontejnerů, po povolení i spuštění, zastavení a restart |
| 🌐 **Weby a API** | Stavový kód, hledaný text na stránce a doba odpovědi |
| ⛏️ **Minecraft** | Dostupnost, odezva a počet hráčů (Java Edition) |
| 🔔 **Upozornění** | Discord a Telegram, při výpadku, po obnovení, při plném disku a před koncem certifikátu |
| 💾 **Plný disk** | Upozornění, když na serveru dochází místo |
| 🔏 **Certifikáty** | Upozornění předem, než certifikát vyprší |
| 📣 **Status stránky** | Veřejná adresa pro zákazníky nebo hráče, bez interních adres |
| 📁 **Výpadky** | Export událostí z Upozornění do CSV s časy v UTC |
| 📱 **Zařízení** | Ovládání z počítače i mobilu, agent i pro Raspberry Pi |

## 📸 Ukázky

<table>
<tr>
<td width="68%"><img src="docs/server.jpg" alt="Detail serveru s grafy procesoru, paměti, sítě a teploty"></td>
<td rowspan="2"><img src="docs/mobil.jpg" alt="Přehled na mobilu"></td>
</tr>
<tr>
<td><img src="docs/kontejnery.jpg" alt="Seznam kontejnerů s tlačítky pro restart a zastavení"></td>
</tr>
</table>

<img src="docs/status.jpg" alt="Veřejná status stránka s dostupností za 90 dní">

## ➕ Přidání dalšího serveru

1. V přehledu klikněte na **Přidat server** a pojmenujte ho.
2. Zkopírujte zobrazený příkaz a spusťte ho na novém serveru. Vypadá takto:

   ```bash
   curl -fsSL https://monitor.example.org/install.sh | sudo sh -s -- --server https://monitor.example.org --token TOKEN
   ```

3. Za pár sekund se server objeví v přehledu.

Agent potřebuje Linux se systemd a procesor amd64, arm64 nebo armv7. Připojuje se sám k NodePulse, takže na sledovaném serveru neotevíráte žádný port.

Chcete-li z dashboardu i ovládat kontejnery, přidejte na konec příkazu `--docker-control`.

<details>
<summary><b>🍓 Raspberry Pi</b></summary>
<br>

Postup je stejný. Skript sám pozná 32bitový i 64bitový systém. Podporované jsou modely s ARMv7 a novější, tedy **Pi 2, 3, 4, 5 a Zero 2 W**. První Pi a původní Zero (ARMv6) nefungují.

</details>

<details>
<summary><b>🗑️ Odebrání agenta</b></summary>
<br>

```bash
sudo systemctl disable --now nodepulse-agent && sudo rm -f /usr/local/bin/nodepulse-agent /etc/nodepulse-agent.env /etc/systemd/system/nodepulse-agent.service
```

</details>

## 🔔 Upozornění

V části **Upozornění** přidejte kanál a odešlete si zkušební zprávu.

- **Discord:** v nastavení kanálu otevřete *Integrace → Webhooky*, vytvořte webhook a vložte jeho adresu.
- **Telegram:** u [@BotFather](https://t.me/BotFather) vytvořte bota a vložte jeho token a ID chatu. Botovi nejdřív napište, jinak vám zprávu poslat nemůže.

U každého monitoru nastavíte, po kolika neúspěšných pokusech se má výpadek ohlásit.

## ⚙️ Nastavení

Všechno je nepovinné. Zkopírujte `.env.example` do `.env`, upravte ho a znovu spusťte `docker compose up -d`.

| Proměnná | Výchozí | Význam |
|---|---|---|
| `NODEPULSE_BIND` | `127.0.0.1` | Adresa pro publikování portu z Dockeru |
| `NODEPULSE_PORT` | `8080` | Port dashboardu |
| `TZ` | `Europe/Prague` | Časové pásmo upozornění a denní dostupnosti |
| `NODEPULSE_RETENTION_DAYS` | `30` | Kolik dní uchovávat podrobnou historii |
| `NODEPULSE_OFFLINE_AFTER` | `30` | Po kolika sekundách ticha je server nedostupný |
| `NODEPULSE_DISK_LIMIT` | `90` | Od kolika procent zaplnění disku upozornit, `0` upozornění vypne |
| `NODEPULSE_DOCKER_CONTROL` | `false` | Ovládání kontejnerů na tomto stroji |
| `POSTGRES_PASSWORD` | | Heslo databáze, jen pro PostgreSQL |

<details>
<summary><b>🐘 PostgreSQL místo SQLite</b></summary>
<br>

Výchozí SQLite nic nastavovat nepotřebuje. Pro PostgreSQL vyplňte v `.env` heslo z písmen a číslic a spusťte:

```bash
docker compose -f compose.yaml -f compose.postgres.yaml up -d --build
```

Data se mezi databázemi nepřenášejí.

</details>

## 🧰 Správa instalace

Ve složce `~/nodepulse` můžete spustit následující příkazy. Pokud Docker vyžaduje oprávnění správce, použijte `sudo`.

| Úloha | Příkaz |
|---|---|
| Ověřit stav | `docker compose ps` |
| Sledovat logy | `docker compose logs -f --tail 50` |
| Restartovat | `docker compose restart` |
| Zastavit | `docker compose stop` |
| Znovu spustit | `docker compose up -d` |

<details>
<summary><b>⬆️ Aktualizace</b></summary>
<br>

Stáhne novou verzi do stejné složky a znovu ji sestaví. Nastavení, účet i historie zůstanou.

```bash
cd ~/nodepulse && curl -fsSL https://codeload.github.com/axlikczz/NodePulse/tar.gz/refs/heads/main | tar -xz --strip-components=1 && docker compose up -d --build
```

Instalátor nepřepisuje existující instalaci. Databáze je uložená v Docker svazku. Příkaz `docker compose down -v` odstraní i data.

</details>

## 🔒 Bezpečnost

- **Ovládání kontejnerů je vypnuté**, dokud ho sami nepovolíte.
- **Agent v Compose má přístup k Docker socketu** a čte disk hostitele. Přístup k socketu se rovná právům správce. Pokud ho nechcete, smažte z `compose.yaml` službu `agent`.
- **Na internet jen přes HTTPS.** Dejte před NodePulse reverzní proxy, například Caddy, která předává hlavičku `Host` a podporuje WebSocket.
- Databáze ukládá otisky hesel a tokenů agentů. Místní agent čte svůj token ze sdíleného svazku `token`. Adresy webhooků a tokeny botů jsou v databázi čitelné, zálohy proto chraňte.

## 🧩 Jak to funguje

```mermaid
flowchart LR
  A[Agent na serveru] -- WebSocket --> S
  P[Agent na Raspberry Pi] -- WebSocket --> S
  S[NodePulse] -- kontroluje --> W[Weby, certifikáty, Minecraft]
  S --> D[(SQLite nebo PostgreSQL)]
  S -- živá data --> B[Dashboard a status stránky]
  S -- upozornění --> N[Discord a Telegram]
```

Server i agent jsou v Go. Dashboard je v Next.js a Tailwindu a servíruje ho přímo server, takže běží jediný kontejner.

| Složka | Obsah |
|---|---|
| `cmd/` | Spouštěcí soubory serveru a agenta |
| `internal/` | Sběr dat, kontroly, upozornění, databáze a API |
| `web/` | Dashboard a status stránky |
| `deploy/` | Instalační skript agenta |

Testy spustíte bez instalace Go:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.26 go test ./...
```

GitHub Actions při každém pushi a pull requestu kontrolují Go, SQLite, PostgreSQL, TypeScript, sestavení dashboardu a spuštění serveru. Proměnnou `TEST_POSTGRES_URL` nastavujte výhradně pro prázdnou testovací databázi, testy mažou její obsah.

## 📄 Licence

[MIT](LICENSE)
