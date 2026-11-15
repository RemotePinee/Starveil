# 本地与 CI 共用同一套命令；不在这里塞只有某一方能跑的步骤。
.PHONY: gate gate-short build test lint fmt tidy run admin-gate smoke deploy verify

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

admin-gate:      ## 后台闸门（typecheck + oxlint + 令牌）
	cd admin && npm run gate

smoke:           ## 端到端冒烟（需服务已启动）
	BASE=$${BASE:-http://127.0.0.1:8080} ADMIN_PASSWORD=$$ADMIN_PASSWORD go run ./tools/smoke

deploy:          ## 构建并发布到服务器（需要 DEPLOY_HOST）
	./scripts/deploy.sh

verify: gate lint admin-gate  ## 提交前应有的全绿状态
