// Command gate 是本仓库的唯一闸门：本地与 CI 跑同一个命令。
//
//	go run ./tools/gate
//
// 顺序按"便宜且先失败"排：格式 → 文件规模 → vet → 单测。
// 任何一步失败即退出，错误原样透出，不吞。
//
// 竞态检测（-race）不在这里：Windows 本地缺 cgo 跑不了，放 CI 的 Linux job。
package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// maxFileLines 与客户端 verifyFileLength 同阈值：目标 400、硬上限 450。
const maxFileLines = 450

func main() {
	steps := []struct {
		name string
		run  func() error
	}{
		{"gofmt", checkFormat},
		{"filesize", checkFileSize},
		{"vet", func() error { return run("go", "vet", "./...") }},
		{"test", func() error { return run("go", "test", "./...") }},
	}

	for _, s := range steps {
		fmt.Printf("\n=== %s ===\n", s.name)
		if err := s.run(); err != nil {
			fmt.Fprintf(os.Stderr, "\n✗ %s 失败: %v\n", s.name, err)
			os.Exit(1)
		}
	}
	fmt.Println("\n✓ 全部闸门通过")
}

// checkFormat 用 gofmt -l 找未格式化的文件；有输出即失败。
func checkFormat() error {
	out, err := exec.CommandContext(context.Background(), "gofmt", "-l", ".").Output()
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return nil
	}
	return fmt.Errorf("以下文件未格式化（gofmt -w）:\n%s", trimmed)
}

// checkFileSize 限制单个 .go 文件行数，避免出现千行大文件。
func checkFileSize() error {
	offenders, err := oversizedFiles()
	if err != nil {
		return err
	}
	if len(offenders) == 0 {
		return nil
	}
	return fmt.Errorf("文件超出 %d 行，请拆分:\n%s", maxFileLines, strings.Join(offenders, "\n"))
}

func oversizedFiles() ([]string, error) {
	var offenders []string
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skipDir(d) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		lines, readErr := countLines(path)
		if readErr != nil {
			return readErr
		}
		if lines > maxFileLines {
			offenders = append(offenders, fmt.Sprintf("%s: %d 行（上限 %d）", path, lines, maxFileLines))
		}
		return nil
	})
	return offenders, err
}

func skipDir(d os.DirEntry) bool {
	if !d.IsDir() {
		return false
	}
	switch d.Name() {
	case ".git", "vendor", "node_modules", "bin":
		return true
	}
	return false
}

func countLines(path string) (int, error) {
	//nolint:gosec // 路径来自本仓库 WalkDir，不接受外部输入
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strings.Count(string(data), "\n") + 1, nil
}

// run 执行外部命令并把输出直接接到当前进程，失败时返回错误（不包装、不丢输出）。
func run(name string, args ...string) error {
	//nolint:gosec // 命令名与参数为常量，不接受外部输入
	cmd := exec.CommandContext(context.Background(), name, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}
