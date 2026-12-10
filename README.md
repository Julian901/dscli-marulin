# dscli · Marulin

Терминальный помощник для работы с кодом через веб-чат DeepSeek. **Без API и API-ключа.** Форк [dscli/dscli](https://github.com/dscli/dscli), версия **0.9.4**.

![Интерфейс Marulin: выбор чата и последние сообщения — демонстрация](docs/terminal.png)

- Постоянный чат: запускайте `dscli` и пишите сообщения.
- `Ctrl+V` — изображение или текст; картинки передаются как визуальные вложения.
- `/resume` — выбор последних чатов по названию и номеру; `/resume last` — последний. При открытии видны последние сообщения.
- `/new` — новый диалог; `/exit` или `Ctrl+D` — выход.
- Для капчи и входа показывается та же вкладка браузера; после проверки она сворачивается.
- `dscli webchat --keep=last` сохраняет поведение оригинала: может выполнить незавершённые команды.

### Запуск

Скачайте **dscli-linux-amd64** из [Releases](https://github.com/Julian901/dscli-marulin/releases), затем:

```bash
chmod +x dscli-linux-amd64
./dscli-linux-amd64
```

Нужны Chrome/Chromium и аккаунт DeepSeek. Linux/X11: `xclip` для буфера и `xdotool` для сворачивания; Wayland: `wl-paste`. Проверено на Linux/X11.

Из исходников: Go 1.27.1+, `go build -o dscli .`.

API-клиент, API-команды и зависимые базы данных удалены. Автор модификации — **Marulin / Julian901**. [Apache-2.0](LICENSE) · [NOTICE](NOTICE).
