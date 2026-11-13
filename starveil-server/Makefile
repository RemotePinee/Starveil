# 本地与 CI 共用同一套命令；不在这里塞只有某一方能跑的步骤。
.PHONY: gate gate-short build test lint fmt tidy run

gate:            ## 全量闸门（CI 跑这个）
	go run ./tools/gate

gate-short:      ## 本地快速自查（跳过 -race）
	go run ./tools/gate -short

build:
	go build -trimpath -o bin/api ./cmd/api

test:
	go test ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

run:
	go run ./cmd/api
