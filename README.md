<p align="center">
  <img src="docs/banner.png" alt="dscli · Marulin" width="640">
</p>

<p align="center"><b>English</b> | <a href="README.ru.md">Русский</a></p>

<p align="center"><b>Terminal coding assistant that works through the DeepSeek web chat. No API, no API key.</b></p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.1+-00ADD8?style=flat-square">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-X11_|_Wayland-blue?style=flat-square">
  <img alt="API key" src="https://img.shields.io/badge/API_key-not_needed-2BB8A6?style=flat-square">
  <img alt="License" src="https://img.shields.io/badge/License-Apache--2.0-green?style=flat-square">
</p>

<p align="center"><a href="#features">Features</a> · <a href="#install">Install</a> · <a href="#commands">Commands</a> · <a href="#credits-and-license">Credits</a></p>

---

> [!IMPORTANT]
> DeepSeek is now paid, so there is little point in this project. It targets the **free mode only**; whether anything gets charged depends on DeepSeek's future policy.

![Chat picker and latest messages in the terminal (demo)](docs/terminal.png)

## Features

- Persistent chat: scroll history with PgUp / PgDn or the mouse wheel.
- Reasoning is hidden by default; Tab or a click on ▶ expands it. XML and internal scripts stay out of the chat.
- Select any text with the mouse to copy it to the clipboard; a short notice appears top right.
- `Ctrl+V` pastes text or an image (sent as a visual attachment).
- CAPTCHA or sign-out brings up the same browser tab, which minimizes after you log in. The profile is kept.

The interface itself is in Russian.

## Install

Download **dscli-linux-amd64** from [Releases](https://github.com/Julian901/dscli-marulin/releases):

```bash
chmod +x dscli-linux-amd64
./dscli-linux-amd64
```

You need Google Chrome or Chromium (Chrome Stable preferred; the sandbox stays on) and a DeepSeek account. Set `DSCLI_CHROME_PATH` to choose the browser. X11 needs `xclip` and `xdotool`, Wayland needs `wl-clipboard`. Tested on Linux / X11.

From source: Go 1.27.1+, `go build -o dscli .`

## Commands

| Command | Action |
|---|---|
| `/resume` | pick a recent chat by title and number |
| `/resume last` | open the latest chat |
| `/new` | start a new chat |
| `/exit`, `Ctrl+D` | quit |
| `dscli webchat --keep=last` | original upstream behaviour: may run unfinished commands |

## Credits and license

Fork of [dscli/dscli](https://github.com/dscli/dscli), version 0.9.5. The API client, API commands and related databases are removed. Modified by **Marulin / Julian901**. [Apache-2.0](LICENSE) · [NOTICE](NOTICE)
