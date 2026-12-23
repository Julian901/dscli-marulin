<p align="center">
  <img src="docs/banner.png" alt="dscli · Marulin" width="640">
</p>

<p align="center"><a href="README.md">English</a> | <b>Русский</b></p>

<p align="center"><b>Терминальный помощник для работы с кодом через веб-чат DeepSeek. Без API и API-ключа.</b></p>

<p align="center">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.27.1+-00ADD8?style=flat-square">
  <img alt="Linux" src="https://img.shields.io/badge/Linux-X11_|_Wayland-blue?style=flat-square">
  <img alt="API key" src="https://img.shields.io/badge/API_key-not_needed-2BB8A6?style=flat-square">
  <img alt="License" src="https://img.shields.io/badge/License-Apache--2.0-green?style=flat-square">
</p>

<p align="center"><a href="#возможности">Возможности</a> · <a href="#установка">Установка</a> · <a href="#команды">Команды</a> · <a href="#авторство-и-лицензия">Авторство</a></p>

---

> [!IMPORTANT]
> DeepSeek стал платным, поэтому смысла в этой разработке немного. Она сделана **только для бесплатного режима**; списания зависят от будущей политики самих DeepSeek.

![Выбор чата и последние сообщения в терминале (демо)](docs/terminal.png)

## Возможности

- Постоянный чат: история прокручивается PgUp / PgDn или колесом мыши.
- Reasoning скрыт; Tab или щелчок по ▶ раскрывает. XML и внутренние скрипты чат не засоряют.
- Выделите любой текст мышью — он скопируется в буфер обмена, справа сверху появится краткое уведомление.
- `Ctrl+V` вставляет текст или картинку (уходит как визуальное вложение).
- При капче или выходе из аккаунта показывается та же вкладка браузера, после входа она сворачивается. Профиль сохраняется.

## Установка

Скачайте **dscli-linux-amd64** из [Releases](https://github.com/Julian901/dscli-marulin/releases):

```bash
chmod +x dscli-linux-amd64
./dscli-linux-amd64
```

Нужны Google Chrome или Chromium (лучше Chrome Stable; sandbox остаётся включён) и аккаунт DeepSeek. Браузер задаётся `DSCLI_CHROME_PATH`. Для X11 нужны `xclip` и `xdotool`, для Wayland `wl-paste`. Проверено на Linux / X11.

Из исходников: Go 1.27.1+, `go build -o dscli .`

## Команды

| Команда | Действие |
|---|---|
| `/resume` | выбор недавнего чата по названию и номеру |
| `/resume last` | открыть последний чат |
| `/new` | новый диалог |
| `/exit`, `Ctrl+D` | выход |
| `dscli webchat --keep=last` | поведение оригинала: может выполнить незавершённые команды |

## Авторство и лицензия

Форк [dscli/dscli](https://github.com/dscli/dscli), версия 0.9.5. API-клиент, API-команды и связанные базы данных удалены. Автор модификации: **Marulin / Julian901**. [Apache-2.0](LICENSE) · [NOTICE](NOTICE)
