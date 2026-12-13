ifeq ($(OS),Windows_NT)
BINARY ?= pdns-panel.exe
else
BINARY ?= pdns-panel
endif

VERSION ?= 1.0.0
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X main.Version=$(VERSION) -X main.BuildDate=$(BUILD_DATE)

.PHONY: all frontend build build-go dist test vet run clean

all: build

## Сборка SPA (Vite -> frontend/dist, попадает в бинарник через go:embed)
frontend:
	npm --prefix frontend ci
	npm --prefix frontend run build

## Полная сборка: сначала фронтенд, потом Go
build: frontend
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

## Переносимый комплект для Linux: бинарники amd64/arm64 + конфиг и скрипт из bin/
dist: frontend
	mkdir -p bin
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/pdns-panel-linux-amd64 .
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/pdns-panel-linux-arm64 .
	chmod +x bin/install.sh
	@echo "Готово: bin/ (бинарники, config.json, install.sh)"

## Только Go (если frontend/dist уже собран)
build-go:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) .

test:
	go test ./...

vet:
	go vet ./...

run: build
	./$(BINARY)

clean:
	rm -rf frontend/dist/assets frontend/dist/index.html frontend/dist/favicon.ico $(BINARY)
