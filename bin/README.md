# Комплект для установки на Linux

Переносите **всю папку `bin`** на сервер (например, в `/root/pdns-panel-install`):
внутри статический бинарник (без зависимостей), готовый `config.yaml` и скрипт
управления сервисом.

```
bin/
  pdns-panel-linux-amd64   статический бинарник (x86_64)
  pdns-panel-linux-arm64   статический бинарник (aarch64/arm64)
  config.yaml              конфигурация (YAML): порт 3001, PowerDNS, admin/login
  pdns-panel.service       systemd-юнит (шаблон, ставится как есть)
  install.sh               TUI-менеджер + CLI-команды
  README.md                этот файл
```

## Установка

Интерактивно (меню в стиле whiptail/dialog):

```bash
cd /root/pdns-panel-install
chmod +x install.sh
sudo ./install.sh            # откроется меню
```

Меню: 1 — Установить/переустановить, 2 — Запустить, 3 — Остановить,
4 — Перезапустить, 5 — Проверить API (curl), 6 — Логи (journalctl в прокрутке),
7 — Информация, 8 — Обновить бинарник, 9 — Удалить (данные сохранить),
10 — Удалить вместе с данными. Нужен `whiptail` (обычно уже есть) или `dialog`:

```bash
sudo apt install whiptail      # Debian/Ubuntu
sudo dnf install newt          # RHEL/Fedora
```

Одной командой, без меню (удобно для скриптов и ssh):

```bash
sudo ./install.sh install        # создать пользователя, сервис и запустить
sudo ./install.sh test           # curl по /api/health
sudo ./install.sh info           # сведения о сервисе
sudo ./install.sh logs           # журнал (Tail)
```

Скрипт создаёт:
- системного пользователя `pdns-panel` (без shell),
- каталог `/opt/pdns-panel` с бинарником и `config.yaml` (права `0600`),
- systemd-юнит `/etc/systemd/system/pdns-panel.service` (автозапуск, авто-перезапуск),
- БД `/opt/pdns-panel/panel.db` создаётся при первом запуске.

Панель слушает порт **3001** — рядом с `powerdns-admin` (9191) конфликтов нет.
Бинарник выбирается автоматически по `uname -m` (amd64/arm64).

## Первый вход

`http://<сервер>:3001` → **admin / admin_password** (логин и пароль задаются
в `config.yaml`, секция `admin`) → панель сразу потребует сменить пароль.
Дальше: пользователи, группы, права на зоны, при желании 2FA.

> `config.yaml` содержит API-ключ PowerDNS и генерируемый `jwt_secret` — не
> публикуйте этот файл и не коммитьте в репозиторий. В установленном виде он
> лежит с правами `0600` и владельцем `pdns-panel`.

## Забыли пароль администратора

1. В `/opt/pdns-panel/config.yaml` укажите `admin.username`, новый
   `admin.password` и `admin.reset_password: true`.
2. Перезапустите сервис: `sudo systemctl restart pdns-panel`.
3. Войдите с паролем из конфига — панель потребует его сменить.
4. Поставьте `admin.reset_password: false` и перезапустите сервис.

Пока флаг `true`, **каждый** перезапуск снова сбрасывает пароль, завершает
сессии и отключает 2FA. Флага `PANEL_ADMIN_RESET_PASSWORD` нет: настройка
читается только из файла.

## Управление из командной строки

```bash
sudo ./install.sh install [--force-config]   # установить (--force-config перезапишет конфиг)
sudo ./install.sh update                     # заменить бинарник (config.yaml и panel.db сохраняются)
sudo ./install.sh start | stop | restart
sudo ./install.sh status                     # systemctl status
sudo ./install.sh logs                       # последние 50 строк журнала
sudo ./install.sh test                       # curl по /api/health
sudo ./install.sh info                       # сведения о сервисе
sudo ./install.sh uninstall                  # убрать сервис, данные в /opt/pdns-panel остаются
sudo ./install.sh purge                      # убрать сервис вместе с данными
sudo ./install.sh help
```

Обычные команды systemd тоже работают: `systemctl status|restart|stop pdns-panel`,
`journalctl -u pdns-panel -f`.

## Что поправить в config.yaml перед установкой

| Поле | Значение |
|---|---|
| `listen` | `":3001"` — все интерфейсы; `"127.0.0.1:3001"` — только локально |
| `admin.username` / `admin.password` | логин и пароль администратора, создаваемого при первом запуске (по умолчанию `admin` / `admin_password`); `password` также используется при аварийном сбросе |
| `admin.reset_password` | `true` — при каждом запуске сбросить пароль/сессии/2FA и выдать роль `admin`; после восстановления обязательно `false` |
| `powerdns.api_url` | адрес веб-сервера PowerDNS (`http://192.168.200.85:8081`) |
| `powerdns.api_key` | ключ из `pdns.conf` (`api-key=`) |
| `database_path` | оставьте `/opt/pdns-panel/panel.db` |
| `cookie_secure` | `true`, если панель будет доступна по HTTPS через прокси |
| `public_url` | публичный адрес панели — попадёт в письма уведомлений |
| `smtp.enabled` | включить при необходимости (`host`, `from`, логин/пароль) |
| `metrics.enabled` | включить, если собираете метрики Prometheus |
| `jwt_secret` | оставьте пустым — сгенерируется и запишется при первом запуске |

## Если что-то не работает

```bash
journalctl -u pdns-panel -n 50 --no-pager      # журнал сервиса
curl -s http://127.0.0.1:3001/api/health       # публичная проба живости
```

- `PowerDNS недоступен` в интерфейсе — проверьте `api_url`/`api_key` и что
  `webserver-allow-from` в `pdns.conf` разрешает адрес сервера панели.
- Сервис не поднимается — почти всегда причина в `config.yaml`
  (`journalctl` покажет точное поле).
