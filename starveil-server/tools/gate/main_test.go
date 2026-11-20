package main

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateFileSizes(t *testing.T) {
	today := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	future := "2027-03-31"
	past := "2026-01-01"
	path := serverPathPrefix + "internal/big.go"

	tests := []struct {
		name       string
		files      map[string]int
		exemptions map[string]fileExemption
		want       []string
	}{
		{
			name:  "无豁免",
			files: map[string]int{"internal/big.go": 460},
			want:  []string{path + ": 460 行（超过 450，且无豁免；请拆分或登记 config/file-size-exemptions.json）"},
		},
		{
			name:  "有效豁免",
			files: map[string]int{"internal/big.go": 460},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "注册表", Owner: "server", ReviewBy: future},
			},
		},
		{
			name:  "超过豁免额度",
			files: map[string]int{"internal/big.go": 471},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "注册表", Owner: "server", ReviewBy: future},
			},
			want: []string{path + ": 471 行（豁免上限 470，涨了要重新评估）"},
		},
		{
			name:  "豁免缺 reason",
			files: map[string]int{"internal/big.go": 460},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "  ", Owner: "server", ReviewBy: future},
			},
			want: []string{path + ": 豁免缺少 reason"},
		},
		{
			name:  "豁免缺 owner",
			files: map[string]int{"internal/big.go": 460},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "注册表", Owner: " ", ReviewBy: future},
			},
			want: []string{path + ": 豁免缺少 owner"},
		},
		{
			name:  "豁免过期",
			files: map[string]int{"internal/big.go": 460},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "注册表", Owner: "server", ReviewBy: past},
			},
			want: []string{path + ": 豁免 reviewBy 缺失或已过期（2026-01-01）"},
		},
		{
			name:  "失效豁免",
			files: map[string]int{},
			exemptions: map[string]fileExemption{
				path: {Path: path, MaxLines: 470, Reason: "注册表", Owner: "server", ReviewBy: future},
			},
			want: []string{path + ": 豁免已失效（文件不存在或已不超过 450 行），请删除"},
		},
		{
			name:  "其它模块的豁免不参与本闸门",
			files: map[string]int{},
			exemptions: map[string]fileExemption{
				"app/src/main/AppContainer.kt": {Path: "app/src/main/AppContainer.kt", MaxLines: 460, Reason: "容器", Owner: "app", ReviewBy: future},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := evaluateFileSizes(tt.files, tt.exemptions, today)
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}
