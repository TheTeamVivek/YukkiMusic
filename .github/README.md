<div align="center">

# 🎧 YukkiMusic

**A high-performance Telegram voice & video chat music streaming bot — built in Go with TDLib & NTgCalls.**

[![GitHub Stars](https://img.shields.io/github/stars/TheTeamVivek/YukkiMusic?style=for-the-badge&label=Stars&color=FFD700&logo=github&logoColor=white)](https://github.com/TheTeamVivek/YukkiMusic/stargazers)
[![GitHub Forks](https://img.shields.io/github/forks/TheTeamVivek/YukkiMusic?style=for-the-badge&label=Forks&color=00C853&logo=github&logoColor=white)](https://github.com/TheTeamVivek/YukkiMusic/fork)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![TDLib](https://img.shields.io/badge/TDLib-1.8.72-26A69A?style=for-the-badge&logo=telegram&logoColor=white)](https://github.com/AshokShau/gotdbot)
[![License](https://img.shields.io/badge/License-GPL--3.0-FF9800?style=for-the-badge)](../LICENSE)

<br>

<a href="https://heroku.com/deploy?template=https://github.com/TheTeamVivek/YukkiMusic">
  <img src="https://www.herokucdn.com/deploy/button.svg" alt="Deploy to Heroku">
</a>

</div>

---

## ✨ Highlights

| | Feature | Details |
| :---: | :--- | :--- |
| ⚡ | **Go + TDLib Engine** | Built on `gotdbot` + `NTgCalls` for low-latency audio & video VC streaming |
| 🎼 | **Drop-In Providers** | YouTube, Telegram media & profile audios (`@username`), HLS/DASH direct streams, and Fallen API (Spotify, Apple Music, JioSaavn, SoundCloud, etc.) |
| 🎵 | **Personal Playlists** | Create named playlists, save tracks with `+` on the live player, share `pl_<id>` links, or run `/play favorites` |
| 🔁 | **Autoplay & Rich Queue** | YouTube Mix/Related recommendations (`/autoplay`, `/cautoplay`), interactive queue with `Play Now` & per-track removal, pre-download caching |
| 📢 | **Channel Play Mode** | Link a channel via `/setcplay` and control its VC directly from your group (`/cplay`, `/cskip`, `/cautoplay`, `/cqueue`) |
| 🤖 | **Multi-Assistant** | Distribute multiple assistant accounts across chats with automatic room cleanup (`/autoend`, `/automute`, `/autoleave`) |
| 🌍 | **Multi-Language & Rich UI** | English (`en`), हिन्दी (`hi`), العربية (`ar`), Türkçe (`tr`) with Telegram Rich HTML cards and inline search |

---

## 🚀 Quick Start

### 💻 Manual Setup

```bash
# 1. Clone the repository
git clone https://github.com/TheTeamVivek/YukkiMusic.git && cd YukkiMusic

# 2. Install system & native dependencies (Go, FFmpeg, yt-dlp, libtdjson, NTgCalls)
bash install.sh

# 3. Configure environment
cp sample.env .env
# Fill in API_ID, API_HASH, BOT_TOKEN, MONGO_DB_URI, STRING_SESSIONS

# 4. Run
go mod tidy
go run ./cmd/app
```

> [!TIP]
> For production on Linux, build a single binary (`go build -o yukki ./cmd/app`) and run it under `systemd` in the same directory as `libtdjson.so.*` and `.env`.

### 🐳 Docker Deployment

```bash
git clone https://github.com/TheTeamVivek/YukkiMusic.git && cd YukkiMusic
cp sample.env .env   # fill required values
docker compose up -d --build
```

<details>
<summary><b>📜 Docker Commands Cheat-Sheet</b></summary>

```bash
docker compose logs -f yukkimusic          # live logs
docker compose logs --tail=200 yukkimusic  # last 200 lines
docker compose ps                          # container status
docker compose restart yukkimusic          # restart
docker compose stop yukkimusic             # stop (keep container)
docker compose start yukkimusic            # start again
docker compose down                        # full cleanup
git pull && docker compose up -d --build   # update & rebuild
```

</details>

---

## ⚙️ Configuration

All settings are configured via `.env` (see [sample.env](../sample.env)).

| Variable | Description |
| :--- | :--- |
| `API_ID` / `API_HASH` | Telegram API credentials from [my.telegram.org](https://my.telegram.org) |
| `BOT_TOKEN` | Bot token from [@BotFather](https://t.me/BotFather) (alias: `TOKEN`) |
| `MONGO_DB_URI` | MongoDB Atlas or local connection URI |
| `STRING_SESSIONS` | Assistant session string(s) — auto-detects Pyrogram, Telethon, GramJS, mtcute, MTKruto, gotgproto, mtgo, gogram |
| `OWNER_ID` | Bot owner's Telegram user ID |

> [!IMPORTANT]
> **Detailed Guides**
> - 📖 [Configuration Guide](../config/README.md) — all optional limits, flags, and defaults
> - 🍪 [Cookies Guide](../config/cookies/README.md) — set up YouTube cookies
> - 🌍 [Localization Guide](../internal/locales/README.md) — add or edit translations

---

## 🎮 Commands

### 🎵 Playback & Queue

| Command | Description | | Command | Description |
| :--- | :--- | :---: | :--- | :--- |
| `/play <query\|url>` | Play YouTube, TG, profile audio, or `pl_<id>` | | `/queue` | Interactive queue with `Play Now` & remove |
| `/fplay <query>` | Force play immediately | | `/position` | Current track timestamp & speed |
| `/vplay` / `/fvplay` | Stream video in voice chat | | `/remove <idx>` | Remove a track from queue |
| `/pause` / `/resume` | Pause or resume playback | | `/move <from> <to>` | Reorder a queued track |
| `/mute` / `/unmute` | Mute or unmute assistant | | `/clear` | Clear all waiting tracks |
| `/skip` / `/replay` | Skip to next or restart track | | `/seek` / `/seekback` | Seek forward or backward (seconds) |
| `/stop` / `/end` | Stop playback & leave VC | | `/jump <sec>` | Jump to an exact timestamp |
| `/loop <0-10>` | Repeat current track | | `/speed <0.5-4.0>` | Adjust playback tempo |
| `/shuffle` | Randomize queue order | | `/autoplay` | Toggle YouTube recommendations |

### 🎼 Playlists & Channel Play

| Command | Description | | Command | Description |
| :--- | :--- | :---: | :--- | :--- |
| `/playlist` | Browse & manage your playlists | | `/setcplay <target>` | Link a channel (`@user`, ID, `linked`, `off`) |
| `/createplaylist <name>` | Create a new personal playlist | | `/cplay` / `/cfplay` | Play or force-play in linked channel |
| `/addplaylist [id] <q>` | Save track/URL or live VC song | | `/vcplay` / `/fvcplay` | Video playback in linked channel |
| `/delplaylist [id]` | Delete tracks or a playlist | | `/cautoplay` | Toggle autoplay in linked channel |
| `/play favorites` | Play your Favorites (`my_favorites`, `pl_fav`) | | `/c*` variants | `/cpause`, `/cskip`, `/cstop`, `/cqueue`, `/cseek`, etc. |

<details>
<summary><b>🛡️ Chat Settings, Auth & Owner/Sudo Commands</b></summary>

| Command | Scope | Description |
| :--- | :---: | :--- |
| `/settings` | Admin | Interactive chat settings dashboard |
| `/playmode` / `/adminmode` | Admin | Restrict `/play` or admin controls |
| `/cmddelete` / `/cleanmode` / `/nothumb` | Admin | Auto-delete commands, bot replies, or artwork |
| `/auth` / `/delauth` / `/authlist` | Admin / Public | Manage authorized playback users |
| `/reload` / `/creload` | Public / Admin | Refresh admin cache & VC state |
| `/lang [code]` | Public / Admin | Switch language (`en`, `hi`, `ar`, `tr`) |
| `/ping` / `/help` / `/privacy` | Public | Latency, interactive Rich help, privacy policy |
| `/active` / `/stats` / `/logs` / `/json` | Sudo | Live rooms, system stats, logs, message JSON |
| `/autoleave` / `/autoend` / `/automute` / `/logger` | Sudo | Automation toggles & logger channel |
| `/addsudo` / `/delsudo` / `/sudolist` | Owner / Public | Manage sudoers |
| `/blockuser` / `/unblockuser` / `/blockchat` / `/unblockchat` / `/blacklisted` | Owner | Blacklist users or chats |
| `/broadcast` | Owner | Async broadcast (`-nochat`, `-nouser`, `-copy`, `-pin`, `-cancel`) |
| `/maintenance` / `/restart` / `/sh` | Owner | Maintenance mode, restart, server shell |

</details>

---

## 🏗️ Project Structure

```text
YukkiMusic/
├── cmd/app/            # Application entry point
├── config/             # Environment config loader & cookies setup
├── internal/
│   ├── core/           # TDLib clients, rooms, playback engine, buttons, cleanup
│   ├── database/       # MongoDB schemas & persistence
│   ├── locales/        # YAML translations & premium emoji mapping
│   ├── modules/        # Command, callback, and inline handlers
│   ├── platforms/      # Modular drop-in resolvers & downloaders
│   └── utils/          # Admin cache, formatting, URL/media helpers
├── ntgcalls/           # Native NTgCalls Go bindings
├── ubot/               # Userbot call wrapper
├── docker-compose.yml  # Container deployment
└── install.sh          # One-step dependency installer
```

---

## 🤝 Support & Contributing

- 🐛 **Issues & PRs:** [GitHub Issues](https://github.com/TheTeamVivek/YukkiMusic/issues)
- 💬 **Support Chat:** [@TheTeamVk](https://t.me/TheTeamVk)
- 📢 **Updates Channel:** [@TheTeamVivek](https://t.me/TheTeamVivek)

<div align="center">

**Made with ❤️ by [TheTeamVivek](https://github.com/TheTeamVivek)**

<i>Licensed under the GNU General Public License v3.0</i>

</div>
