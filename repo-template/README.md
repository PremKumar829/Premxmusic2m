<p align="center">
  <img src="https://capsule-render.vercel.app/api?type=waving&color=gradient&customColorList=6,11,19,26&height=220&section=header&text=Prime%20X%20Music&fontSize=62&fontColor=ffffff&animation=fadeIn&fontAlignY=38&desc=Next-Generation%20Telegram%20Voice%20Chat%20Music%20Engine&descAlignY=60&descAlign=50" width="100%"/>
</p>

<p align="center">
  <img src="https://readme-typing-svg.demolab.com?font=Fira+Code&weight=600&size=20&pause=1000&color=00E5FF&center=true&vCenter=true&width=620&lines=High-Performance+Go+Voice+Chat+Engine;Ultra-Low+Latency+Music+Streaming;Multi-Assistant+Seamless+Load+Balancing;Built-in+Bot+Clone+System;Developed+%26+Maintained+by+Prem" alt="Typing SVG" />
</p>

<p align="center">
  <a href="https://github.com/PremKumar829/Premxmusic2m/stargazers">
    <img src="https://img.shields.io/github/stars/PremKumar829/Premxmusic2m?style=for-the-badge&logo=github&color=FFD700&labelColor=1a1a2e" alt="GitHub Stars">
  </a>
  <a href="https://github.com/PremKumar829/Premxmusic2m/network/members">
    <img src="https://img.shields.io/github/forks/PremKumar829/Premxmusic2m?style=for-the-badge&logo=github&color=00C853&labelColor=1a1a2e" alt="GitHub Forks">
  </a>
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Language-Go%201.26-00ADD8?style=for-the-badge&logo=go&logoColor=white&labelColor=1a1a2e" alt="Go Version">
  </a>
  <a href="./LICENSE">
    <img src="https://img.shields.io/badge/License-GPL--3.0-blue?style=for-the-badge&logo=opensourceinitiative&logoColor=white&labelColor=1a1a2e" alt="License">
  </a>
  <a href="https://t.me/PrimeXChat07">
    <img src="https://img.shields.io/badge/Telegram-Support-26A69A?style=for-the-badge&logo=telegram&logoColor=white&labelColor=1a1a2e" alt="Support Chat">
  </a>
  <a href="https://t.me/PrimeXmusicupdates">
    <img src="https://img.shields.io/badge/Telegram-Channel-0288D1?style=for-the-badge&logo=telegram&logoColor=white&labelColor=1a1a2e" alt="Updates Channel">
  </a>
</p>

---

## ⚡ Overview & Features

**Prime X Music** is a high-performance, modular Telegram voice chat music bot written in **Go**. Built with native `ntgcalls` CGO audio bindings and the **Prime X** TDLib client engine, it delivers ultra-low latency, crystal-clear sound, and handles high-volume voice call playback with minimal memory overhead.

- 🚀 **Ultra-Low Latency Streaming:** Real-time PCM audio streaming with optimized buffer management.
- 🤖 **Multi-Assistant Pooling:** Distributes group voice chats across multiple assistant userbots with load-balancing.
- 🪞 **Bot Clone System:** Users can clone Prime X Music using their own BotFather token via `/clone`, with owner controls (`/clones`, `/cloneinfo`, `/bcastall`).
- 🎵 **Multi-Platform Music Resolver:** Seamless resolution for YouTube, Spotify, SoundCloud, Ritesh API, and direct Telegram audio files.
- 🎛️ **Full Playback Controls:** `/seek`, `/speed`, `/loop`, `/shuffle`, `/replay`, `/fx`, `/radio`, `/lyrics`.
- 🌐 **Dual Language Support:** English (`en`, default) and Hindi (`hi`).

---

## 🚀 One-Click Cloud Deploy

<p align="center">
  <a href="https://render.com/deploy?repo=https://github.com/PremKumar829/Premxmusic2m">
    <img src="https://render.com/images/deploy-to-render-button.svg" alt="Deploy to Render" height="40">
  </a>
</p>

---

## ⚙️ Configuration Variables

| Variable | Required | Default | Description |
| :--- | :---: | :---: | :--- |
| `API_ID` | **Yes** | — | Telegram API ID from [my.telegram.org](https://my.telegram.org) |
| `API_HASH` | **Yes** | — | Telegram API Hash from [my.telegram.org](https://my.telegram.org) |
| `TOKEN` | **Yes** | — | Telegram Bot Token from [@BotFather](https://t.me/BotFather) |
| `MONGO_DB_URI` | **Yes** | — | MongoDB Connection String (`mongodb+srv://...`) |
| `STRING_SESSIONS` | **Yes** | — | Assistant account session strings |
| `OWNER_ID` | **Yes** | — | Telegram User ID of the bot owner |
| `DB_NAME` | No | `PrimeXMusic` | MongoDB database name |
| `DEFAULT_LANG` | No | `en` | Default language code (`en` or `hi`) |
| `SUPPORT_CHAT` | No | `https://t.me/PrimeXChat07` | Link to Telegram support group |
| `SUPPORT_CHANNEL` | No | `https://t.me/PrimeXmusicupdates` | Link to Telegram announcements channel |
| `MAX_CLONES` | No | `5` | Maximum concurrent cloned bots |

---

## 📜 License & Attribution

Distributed under the **GNU General Public License v3.0**. See [`LICENSE`](./LICENSE) for full details.

Based on upstream GPL-3.0 work by `Kanha-Team/KanhaMusic` (original copyright notices retained in source headers as required by GPL-3.0).

<p align="center">
  <b>Maintained by <a href="https://t.me/PREMGUPTA2M">Prem (@PREMGUPTA2M)</a> · Prime X Music</b>
</p>
