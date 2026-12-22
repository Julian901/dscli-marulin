# dscli · Marulin

> [!IMPORTANT]
> **EN:** DeepSeek is now paid, so there is little point in this project. It targets the **free mode only**; whether anything gets charged depends on DeepSeek's future policy.
>
> **RU:** DeepSeek стал платным, поэтому смысла в этой разработке немного. Она сделана **только для бесплатного режима**; списания зависят от будущей политики самих DeepSeek.

Терминальный помощник для работы с кодом через веб-чат DeepSeek. **Без API и API-ключа.** Форк [dscli/dscli](https://github.com/dscli/dscli), версия **0.9.5**.

![Интерфейс Marulin: выбор чата и последние сообщения — демонстрация](docs/terminal.png)

- Постоянный чат: запускайте `dscli` и пишите сообщения. История прокручивается через PgUp/PgDn или колесо мыши.
- Reasoning скрыт по умолчанию. Tab или щелчок по ▶ раскрывает и сворачивает его; XML и внутренние скрипты не засоряют чат.
- `Ctrl+V` — изображение или текст; картинки передаются как визуальные вложения.
- `/resume` — выбор последних чатов по названию и номеру; `/resume last` — последний. При открытии видны последние сообщения.
- `/new` — новый диалог; `/exit` или `Ctrl+D` — выход.
- Для капчи и выхода из аккаунта показывается та же вкладка браузера; после входа она сворачивается. Профиль сохраняется, лишних перезагрузок страницы нет.
- `dscli webchat --keep=last` сохраняет поведение оригинала: может выполнить незавершённые команды.

### Запуск

Скачайте **dscli-linux-amd64** из [Releases](https://github.com/Julian901/dscli-marulin/releases), затем:

```bash
chmod +x dscli-linux-amd64
./dscli-linux-amd64
```

Нужны обычный Google Chrome/Chromium и аккаунт DeepSeek. Предпочтителен Chrome Stable; sandbox остаётся включённым. `DSCLI_CHROME_PATH` позволяет указать браузер. Linux/X11: `xclip` для буфера и `xdotool` для сворачивания; Wayland: `wl-paste`. Проверено на Linux/X11.

Из исходников: Go 1.27.1+, `go build -o dscli .`.

API-клиент, API-команды и зависимые базы данных удалены. Автор модификации — **Marulin / Julian901**. [Apache-2.0](LICENSE) · [NOTICE](NOTICE).
