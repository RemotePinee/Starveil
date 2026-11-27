// Command migrate 只做一件事：把 migrations/ 里未应用的脚本跑完。
//
//	go run ./cmd/migrate            # 用 DB_DSN
//	DB_DSN='user:pass@tcp(...)/db' go run ./cmd/migrate
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/RemotePinee/starveil-server/internal/platform/migrate"
	"github.com/RemotePinee/starveil-server/migrations"
)

func main() {
	if err := run(); err != nil {
		_, _ = os.Stderr.WriteString("migrate failed: " + err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		return fmt.Errorf("需要 DB_DSN 环境变量")
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	// 给足千万级表（如 vod_episode）在线建索引的时间，避免中途超时把迁移卡在 running。
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	applied, err := migrate.Apply(ctx, db, migrations.FS)
	if err != nil {
		return err
	}
	fmt.Printf("migrate: 应用 %d 个文件\n", applied)
	return nil
}
