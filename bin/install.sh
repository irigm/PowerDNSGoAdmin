#!/usr/bin/env bash
#
# PowerDNS Admin Service Manager
# Менеджер сервиса панели управления PowerDNS (Go, single binary).
#
# Интерактивно (TUI, без аргументов):   sudo ./install.sh
# Из скриптов и по ssh:                  sudo ./install.sh install|update|uninstall|purge|start|stop|restart|status|logs|test|info
#
# Требует: systemd, sudo, curl. Для TUI — whiptail (или dialog).
#
set -euo pipefail

SERVICE_NAME="pdns-panel"
SERVICE_FILE="pdns-panel.service"
SERVICE_DIR="$(cd "$(dirname "$0")" && pwd)"
SYSTEMD_PATH="/etc/systemd/system/${SERVICE_NAME}.service"

PREFIX="/opt/pdns-panel"
RUN_USER="pdns-panel"
BINARY="${PREFIX}/pdns-panel"
CONFIG="${PREFIX}/config.yaml"
DB="${PREFIX}/panel.db"
DEFAULT_PORT="3001"

DIALOG_CMD=""
DIALOG_TITLE="PowerDNS Admin Service"

# Цвета — реальные ESC-последовательности, чтобы работали и в echo, и в heredoc
red="$(printf '\033[0;31m')"
green="$(printf '\033[0;32m')"
yellow="$(printf '\033[1;33m')"
nc="$(printf '\033[0m')"

step()  { echo -e "${green}[+]${nc} $*"; }
warn()  { echo -e "${yellow}[!]${nc} $*"; }
error() { echo -e "${red}[x]${nc} $*"; }
die()   { error "$*"; exit 1; }

# ---------------------------------------------------------------------------
# Вспомогательные функции
# ---------------------------------------------------------------------------

need_root() {
    if [ "$(id -u)" -ne 0 ]; then
        die "нужны права root: sudo $0 $*"
    fi
}

detect_dialog() {
    if command -v whiptail >/dev/null 2>&1; then
        DIALOG_CMD="whiptail"
    elif command -v dialog >/dev/null 2>&1; then
        DIALOG_CMD="dialog"
    else
        return 1
    fi
    return 0
}

# Бинарник для текущей архитектуры из комплекта
pick_binary() {
    case "$(uname -m)" in
        x86_64|amd64)  echo "${SERVICE_DIR}/pdns-panel-linux-amd64" ;;
        aarch64|arm64) echo "${SERVICE_DIR}/pdns-panel-linux-arm64" ;;
        *)             echo "${SERVICE_DIR}/pdns-panel-linux-$(uname -m)" ;;
    esac
}

# Конфиг для чтения: установленный, иначе из комплекта
config_file() {
    if [ -f "$CONFIG" ]; then
        echo "$CONFIG"
    else
        echo "${SERVICE_DIR}/config.yaml"
    fi
}

# Порт панели из config.yaml (без jq)
config_port() {
    local port
    port="$(sed -nE 's/^[[:space:]]*listen:[[:space:]]*"?[^":]*:([0-9]+)"?.*$/\1/p' "$(config_file)" 2>/dev/null | head -n1)"
    echo "${port:-$DEFAULT_PORT}"
}

service_status() {
    if systemctl is-active --quiet "$SERVICE_NAME" 2>/dev/null; then
        echo "active"
    elif [ -f "$SYSTEMD_PATH" ] && systemctl is-enabled --quiet "$SERVICE_NAME" 2>/dev/null; then
        echo "inactive"
    elif [ -f "$SYSTEMD_PATH" ]; then
        echo "inactive"
    else
        echo "not-installed"
    fi
}

status_label() {
    case "$(service_status)" in
        active)        echo "АКТИВЕН" ;;
        inactive)      echo "ОСТАНОВЛЕН" ;;
        not-installed) echo "НЕ УСТАНОВЛЕН" ;;
    esac
}

check_installed() {
    local ok=0
    [ -x "$BINARY" ] || { error "Бинарник не найден: $BINARY"; ok=1; }
    [ -f "$CONFIG" ] || { error "Конфиг не найден: $CONFIG"; ok=1; }
    [ -f "$SYSTEMD_PATH" ] || { error "Юнит не найден: $SYSTEMD_PATH"; ok=1; }
    return "$ok"
}

ensure_user() {
    if ! id -u "$RUN_USER" >/dev/null 2>&1; then
        step "Создаю системного пользователя ${RUN_USER}"
        if command -v useradd >/dev/null 2>&1; then
            # Debian/Ubuntu/RHEL (shadow-utils)
            useradd -r -s /usr/sbin/nologin -d "$PREFIX" "$RUN_USER" 2>/dev/null ||
                useradd -r -s /sbin/nologin -d "$PREFIX" "$RUN_USER" ||
                die "не удалось создать пользователя ${RUN_USER} (создайте вручную или запустите install от root)"
        elif command -v adduser >/dev/null 2>&1; then
            # Alpine/busybox: -S системный, -D без пароля, -H без домашнего каталога
            addgroup -S "$RUN_USER" 2>/dev/null || true
            adduser -S -D -H -G "$RUN_USER" -h "$PREFIX" -s /sbin/nologin "$RUN_USER" 2>/dev/null ||
                adduser --system --no-create-home --home "$PREFIX" --shell /sbin/nologin "$RUN_USER" 2>/dev/null ||
                adduser --system --no-create-home --home "$PREFIX" "$RUN_USER" ||
                die "не удалось создать пользователя ${RUN_USER}"
        else
            die "не найдены useradd/adduser — создайте пользователя ${RUN_USER} вручную и повторите install"
        fi
    fi
}

install_binary() {
    local bin
    bin="$(pick_binary)"
    [ -f "$bin" ] || die "не найден бинарник для $(uname -m): $bin"
    install -d -m 0750 -o "$RUN_USER" -g "$RUN_USER" "$PREFIX"
    install -m 0750 -o "$RUN_USER" -g "$RUN_USER" "$bin" "$BINARY"
    step "Бинарник установлен: $BINARY"
}

install_config() {
    local force="${1:-0}"
    [ -f "${SERVICE_DIR}/config.yaml" ] || die "не найден ${SERVICE_DIR}/config.yaml"
    if [ -f "$CONFIG" ] && [ "$force" -eq 0 ]; then
        chown "$RUN_USER:$RUN_USER" "$CONFIG"
        chmod 0600 "$CONFIG"
        warn "config.yaml уже есть — оставляю существующий (перезапись: install --force-config)"
        return
    fi
    install -m 0600 -o "$RUN_USER" -g "$RUN_USER" "${SERVICE_DIR}/config.yaml" "$CONFIG"
    step "Конфигурация установлена: $CONFIG"
}

install_unit() {
    if [ -f "${SERVICE_DIR}/${SERVICE_FILE}" ]; then
        install -m 0644 "${SERVICE_DIR}/${SERVICE_FILE}" "$SYSTEMD_PATH"
    else
        write_unit
    fi
    systemctl daemon-reload
    step "Юнит установлен: $SYSTEMD_PATH"
}

# Юнит «на месте» — используется, если файла нет в комплекте
write_unit() {
    cat > "$SYSTEMD_PATH" <<EOF
[Unit]
Description=PowerDNS Admin (single binary panel)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${RUN_USER}
Group=${RUN_USER}
WorkingDirectory=${PREFIX}
ExecStart=${BINARY} -config ${CONFIG}
Restart=always
RestartSec=3
StandardOutput=journal
StandardError=journal
SyslogIdentifier=${SERVICE_NAME}
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadOnlyPaths=/
ReadWritePaths=${PREFIX}

[Install]
WantedBy=multi-user.target
EOF
    chmod 0644 "$SYSTEMD_PATH"
}

# ---------------------------------------------------------------------------
# Команды
# ---------------------------------------------------------------------------

do_install() {
    local force="${1:-0}"
    step "Установка ${SERVICE_NAME}..."
    ensure_user
    install_binary
    install_config "$force"
    install_unit
    systemctl enable "$SERVICE_NAME" >/dev/null 2>&1 || true
    systemctl restart "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        step "Сервис установлен и запущен."
        echo "    Панель:     http://<сервер>:$(config_port)"
        echo "    Первый вход: admin / admin_password (панель попросит сменить пароль)"
        echo "    Логи:       sudo journalctl -u ${SERVICE_NAME} -f"
    else
        error "Сервис не запустился. Последние строки журнала:"
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager --output=cat || true
        return 1
    fi
}

do_update() {
    step "Обновление бинарника (конфиг и БД сохраняются)..."
    ensure_user
    install_binary
    install_unit
    systemctl restart "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        step "Обновление применено, сервис перезапущен."
    else
        error "Сервис не запустился после обновления."
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager --output=cat || true
        return 1
    fi
}

do_uninstall() {
    local purge="${1:-0}"
    step "Удаление сервиса..."
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
    systemctl disable "$SERVICE_NAME" 2>/dev/null || true
    rm -f "$SYSTEMD_PATH"
    systemctl daemon-reload

    if [ "$purge" -eq 1 ]; then
        rm -rf "$PREFIX"
        id -u "$RUN_USER" >/dev/null 2>&1 && userdel "$RUN_USER" 2>/dev/null || true
        step "Сервис, данные и пользователь удалены."
    else
        step "Сервис удалён. Данные сохранены: $PREFIX (config.yaml, panel.db)"
        echo "    Полное удаление: sudo $0 purge"
    fi
}

do_start() {
    check_installed || return 1
    step "Запуск ${SERVICE_NAME}..."
    systemctl start "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        echo "Сервис запущен на порту $(config_port)"
    else
        error "Сервис не запустился. Проверьте логи: sudo journalctl -u $SERVICE_NAME -n 20"
        return 1
    fi
}

do_stop() {
    step "Остановка ${SERVICE_NAME}..."
    systemctl stop "$SERVICE_NAME"
    echo "Сервис остановлен."
}

do_restart() {
    check_installed || return 1
    step "Перезапуск ${SERVICE_NAME}..."
    systemctl restart "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        echo "Сервис перезапущен."
    else
        error "Сервис не запустился."
        return 1
    fi
}

do_status() {
    systemctl --no-pager --full status "$SERVICE_NAME" || true
}

do_logs() {
    journalctl -u "$SERVICE_NAME" --no-pager -n 50 --output=cat
    if [ -t 0 ]; then
        read -rp "Нажмите Enter для возврата..."
    fi
}

# Проверка API панели
do_test() {
    local port code
    port="$(config_port)"
    step "Проверка API панели на порту ${port}..."
    code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:${port}/api/health" 2>/dev/null || true)"
    code="${code:-000}"
    if [ "$code" = "200" ]; then
        echo -e "${green}OK${nc} — панель отвечает (HTTP $code)"
        echo "    Тело ответа: $(curl -s "http://127.0.0.1:${port}/api/health" 2>/dev/null)"
    else
        echo -e "${red}FAIL${nc} — HTTP $code. Панель не отвечает."
        echo "    Проверьте: sudo journalctl -u $SERVICE_NAME -n 20"
    fi
    if [ -t 0 ]; then
        read -rp "Нажмите Enter для возврата..."
    fi
}

# info_text [plain] — plain=1 убирает ANSI (для whiptail/dialog)
info_text() {
    local plain="${1:-0}"
    local status port
    status="$(service_status)"
    port="$(config_port)"
    if [ "$plain" -eq 0 ]; then
        case "$status" in
            active)        status="${green}АКТИВЕН${nc}" ;;
            inactive)      status="${yellow}ОСТАНОВЛЕН${nc}" ;;
            not-installed) status="${red}НЕ УСТАНОВЛЕН${nc}" ;;
        esac
    else
        status="$(status_label)"
    fi

    cat <<EOF
Сервис:    ${SERVICE_NAME}
Статус:    ${status}
Бинарник:  ${BINARY}
Конфиг:    ${CONFIG}
База:      ${DB}
Порт:      ${port}
PowerDNS:  $(sed -nE 's/^[[:space:]]*api_url:[[:space:]]*"?([^"]+)"?[[:space:]]*$/\1/p' "$(config_file)" 2>/dev/null | head -n1)
Юнит:      ${SYSTEMD_PATH}

Панель:    http://<сервер>:${port}
Проба:     GET /api/health   (публичная)
Документация API: GET /api/openapi.json
EOF
}

do_info() {
    if [ -n "$DIALOG_CMD" ] && [ -t 0 ]; then
        $DIALOG_CMD --title "$DIALOG_TITLE" --msgbox "$(info_text 1)" 20 78
    else
        info_text
    fi
}

# ---------------------------------------------------------------------------
# TUI
# ---------------------------------------------------------------------------

do_logs_tui() {
    local file
    file="$(mktemp)"
    journalctl -u "$SERVICE_NAME" --no-pager -n 100 --output=cat > "$file" 2>/dev/null || echo "Журнал недоступен" > "$file"
    $DIALOG_CMD --title "Логи ${SERVICE_NAME}" --scrolltext --textbox "$file" 24 100
    rm -f "$file"
}

# Меню обновления: перезапуск после замены бинарника
do_update_tui() {
    if $DIALOG_CMD --title "$DIALOG_TITLE" --yesno \
        "Обновить бинарник панели?\n\nconfig.yaml и panel.db сохраняются." 10 62; then
        do_update || true
    fi
}

main_menu() {
    while true; do
        local choice
        choice=$($DIALOG_CMD --title "$DIALOG_TITLE" \
            --cancel-button "Выход" \
            --menu "PowerDNS Admin  •  статус: $(status_label)\nВыберите действие:" 21 74 11 \
            "1"  "Установить / переустановить сервис" \
            "2"  "Запустить" \
            "3"  "Остановить" \
            "4"  "Перезапустить" \
            "5"  "Проверить API (curl /api/health)" \
            "6"  "Показать логи (journalctl)" \
            "7"  "Информация о сервисе" \
            "8"  "Обновить бинарник (update)" \
            "9"  "Удалить сервис (данные сохранить)" \
            "10" "Удалить сервис вместе с данными" \
            3>&1 1>&2 2>&3) || break

        case "$choice" in
            1)  do_install 0 || true ;;
            2)  do_start || true ;;
            3)  do_stop || true ;;
            4)  do_restart || true ;;
            5)  do_test || true ;;
            6)  do_logs_tui || true ;;
            7)  do_info ;;
            8)  do_update_tui ;;
            9)  do_uninstall 0 || true ;;
            10)
                if $DIALOG_CMD --title "$DIALOG_TITLE" --yesno \
                    "Удалить сервис ВМЕСТЕ с данными?\n\nБудут удалены ${PREFIX} (config.yaml, panel.db) и пользователь ${RUN_USER}." 11 70; then
                    do_uninstall 1 || true
                fi
                ;;
        esac

        if [ -t 0 ]; then
            read -rp "Нажмите Enter для продолжения..."
        fi
    done

    clear
    echo "Выход. Сервис продолжает работать в фоне."
}

usage() {
    cat <<EOF
Управление сервисом ${SERVICE_NAME}

Интерактивно:  sudo $0            (TUI-меню, нужен whiptail или dialog)

Команды:
  sudo $0 install [--force-config]   установить и запустить
  sudo $0 update                     обновить бинарник (конфиг сохраняется)
  sudo $0 uninstall                  удалить сервис, данные оставить
  sudo $0 purge                      удалить сервис и данные
  sudo $0 start | stop | restart     управление сервисом
  sudo $0 status | logs | info       состояние, журнал, сведения
  sudo $0 test                       проверка API панели

Каталог установки: ${PREFIX}
Файлы комплекта:   $(basename "$(pick_binary)"), config.yaml, ${SERVICE_FILE}
EOF
}

# ---------------------------------------------------------------------------
# main
# ---------------------------------------------------------------------------

if [ "$(id -u)" -ne 0 ]; then
    warn "Скрипт изменяет systemd-сервис — запускать нужно через sudo."
fi

case "${1:-}" in
    "")
        if detect_dialog && [ -t 0 ]; then
            main_menu
        else
            warn "whiptail/dialog не найдены или нет терминала — показываю команды."
            usage
        fi
        ;;
    install)   need_root "$@"; force=0; [ "${2:-}" = "--force-config" ] && force=1; do_install "$force" ;;
    update)    need_root "$@"; do_update ;;
    uninstall) need_root "$@"; do_uninstall 0 ;;
    purge)     need_root "$@"; do_uninstall 1 ;;
    start)     need_root "$@"; do_start ;;
    stop)      need_root "$@"; do_stop ;;
    restart)   need_root "$@"; do_restart ;;
    status)    do_status ;;
    logs)      do_logs ;;
    test)      do_test ;;
    info)      do_info ;;
    menu)      detect_dialog || die "нужен whiptail или dialog"; main_menu ;;
    -h|--help|help) usage ;;
    *)         error "неизвестная команда: $1"; echo; usage; exit 1 ;;
esac
