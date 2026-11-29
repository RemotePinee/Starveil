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
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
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

// checkFileSize 限制单个 .go 文件行数。450 是触发判断：拆分或登记豁免，
// 不是无条件硬拆。豁免文件与 Android/前端共用仓库根的 config/file-size-exemptions.json。
func checkFileSize() error {
	files, err := oversizedFiles()
	if err != nil {
		return err
	}
	exemptions, err := loadExemptions()
	if err != nil {
		return err
	}
	offenders := evaluateFileSizes(files, exemptions, time.Now())
	if len(offenders) == 0 {
		return nil
	}
	return fmt.Errorf(
		"文件规模闸门失败：450 行是触发判断，不是必须拆。\n"+
			"拆分按职责切；不拆请在 config/file-size-exemptions.json 登记 reason/owner/reviewBy。\n%s",
		strings.Join(offenders, "\n"),
	)
}

const serverPathPrefix = "starveil-server/"

type fileExemption struct {
	Path     string `json:"path"`
	MaxLines int    `json:"maxLines"`
	Reason   string `json:"reason"`
	Owner    string `json:"owner"`
	ReviewBy string `json:"reviewBy"`
}

func loadExemptions() (map[string]fileExemption, error) {
	path := filepath.Join("..", "config", "file-size-exemptions.json")
	data, err := os.ReadFile(path) //nolint:gosec // path 固定为仓库内 config/file-size-exemptions.json

	if errors.Is(err, os.ErrNotExist) {
		return map[string]fileExemption{}, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Exemptions []fileExemption `json:"exemptions"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("解析 %s: %w", path, err)
	}
	out := make(map[string]fileExemption, len(doc.Exemptions))
	for _, ex := range doc.Exemptions {
		out[filepath.ToSlash(ex.Path)] = ex
	}
	return out, nil
}

// evaluateFileSizes 只处理超过 450 行的文件；豁免是固定额度，不是永久豁免。
func evaluateFileSizes(files map[string]int, exemptions map[string]fileExemption, today time.Time) []string {
	var offenders []string
	for path, lines := range files {
		repoPath := serverPathPrefix + filepath.ToSlash(path)
		ex, ok := exemptions[repoPath]
		if !ok {
			offenders = append(offenders, fmt.Sprintf(
				"%s: %d 行（超过 %d，且无豁免；请拆分或登记 config/file-size-exemptions.json）",
				repoPath, lines, maxFileLines,
			))
			continue
		}
		if lines > ex.MaxLines {
			offenders = append(offenders, fmt.Sprintf(
				"%s: %d 行（豁免上限 %d，涨了要重新评估）", repoPath, lines, ex.MaxLines,
			))
		}
		if strings.TrimSpace(ex.Reason) == "" {
			offenders = append(offenders, repoPath+": 豁免缺少 reason")
		}
		if strings.TrimSpace(ex.Owner) == "" {
			offenders = append(offenders, repoPath+": 豁免缺少 owner")
		}
		reviewBy, err := time.Parse("2006-01-02", ex.ReviewBy)
		if err != nil || reviewBy.Before(today) {
			offenders = append(offenders, fmt.Sprintf(
				"%s: 豁免 reviewBy 缺失或已过期（%s）", repoPath, ex.ReviewBy,
			))
		}
	}
	for repoPath := range exemptions {
		if !strings.HasPrefix(repoPath, serverPathPrefix) || !strings.HasSuffix(repoPath, ".go") {
			continue // 非 Go 文件的豁免由 Android / admin / 前端各自的闸门检查
		}
		if _, ok := files[strings.TrimPrefix(repoPath, serverPathPrefix)]; !ok {
			offenders = append(offenders, repoPath+": 豁免已失效（文件不存在或已不超过 450 行），请删除")
		}
	}
	sort.Strings(offenders)
	return offenders
}

func oversizedFiles() (map[string]int, error) {
	offenders := map[string]int{}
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
			offenders[filepath.ToSlash(path)] = lines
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
