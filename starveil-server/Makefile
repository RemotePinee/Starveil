# 本地与 CI 共用同一套命令；不在这里塞只有某一方能跑的步骤。
.PHONY: gate gate-short build test lint fmt tidy run migrate admin-gate smoke deploy verify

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

# 本地开发自动加载 .env（已被 .gitignore 忽略）；CI 与部署走各自的环境来源。
run:
	sh scripts/dev-run.sh go run ./cmd/api

migrate:         ## 应用未执行的迁移（读 DB_DSN，幂等）
	sh scripts/dev-run.sh go run ./cmd/migrate

admin-gate:      ## 后台闸门（typecheck + oxlint + 令牌）
	cd admin && npm run gate

smoke:           ## 端到端冒烟（默认只读；需服务已启动）
	BASE=$${BASE:-http://127.0.0.1:8080} ADMIN_USERNAME=$$ADMIN_USERNAME ADMIN_PASSWORD=$$ADMIN_PASSWORD \
	  SMOKE_SKIP_WRITE=$${SMOKE_SKIP_WRITE:-1} go run ./tools/smoke

smoke-write:     ## 带账号链路的冒烟（用已有账号，不会新建）
	BASE=$${BASE:-http://127.0.0.1:8080} ADMIN_USERNAME=$$ADMIN_USERNAME ADMIN_PASSWORD=$$ADMIN_PASSWORD \
	  SMOKE_SKIP_WRITE=0 SMOKE_USER=$$SMOKE_USER SMOKE_PASSWORD=$$SMOKE_PASSWORD go run ./tools/smoke

deploy:          ## 构建并发布到服务器（需要 DEPLOY_HOST）
	./scripts/deploy.sh

verify: gate lint admin-gate  ## 提交前应有的全绿状态
