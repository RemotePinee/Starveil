package dto_test

// 客户端契约快照测试。
//
// testdata/contract/*.json 每个文件是**一个接口真实下发的 data 部分**（不含
// {code,msg,data} 壳），由本包的用例从 dto 包里的具名 struct 生成。客户端
// （core/network 的 ContractSnapshotTest）拿同一批文件反序列化到自己那份 DTO，
// 任何一边改了字段名/类型/可空性，两边至少有一边立刻红。
//
// 为什么用字节比对而不是反序列化再比：字段改名后 Unmarshal 只会落到默认值，
// 断言仍然是"解析成功"，测不出漂移；字节比对能看见名字本身。
//
// 重新生成快照：
//
//	go test ./internal/transport/dto -run TestContract -update
//
// 改完快照必须跑 scripts/sync-contract.sh 同步到 Kotlin 侧，否则
// TestContractFixturesInSync 会红。

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// contractFixtures 是本包 testdata 下的快照全集：Go 侧是唯一来源。
//
//go:embed testdata/contract/*.json
var contractFixtures embed.FS //nolint:gochecknoglobals // go:embed 只能挂在包级变量上

// update 让用例用当前 sample 重写快照，见文件头的命令。
var update = flag.Bool("update", false, "用当前样本重写 testdata/contract 下的快照") //nolint:gochecknoglobals // flag 只能注册到包级变量

// clientContractDir 是 Kotlin 侧消费快照的目录，相对本包的测试工作目录。
// 客户端仓库可能单独检出，不存在时跳过同步检查。
const clientContractDir = "../../../../core/network/src/test/resources/contract"

// maxDiffLines 是失败时最多打印几处行差异，够定位即可，别刷屏。
const maxDiffLines = 8

// contractCase 是一条接口快照用例。
type contractCase struct {
	// file 是 testdata/contract 下的文件名（不含 .json），按接口路径派生：
	// v1.main/startup -> v1.main.startup；同一路径两种动词加 .get/.post/.delete。
	file string
	// desc 是该接口的业务含义，失败信息里直接带上，省得回头翻文档。
	desc string
	// value 是服务端真实下发的 data；data 为 null 的接口给 nil。
	value any
	// probe 是 value 同类型的零值指针，用于"反解回 struct 再序列化"的反向断言。
	// data 为 null 的接口给 nil（null 无法反解进 struct）。
	probe any
}

// allCases 汇总各域用例表。按域拆文件是为了让每个文件都远低于 450 行。
func allCases() []contractCase {
	var out []contractCase
	for _, group := range [][]contractCase{
		homeCases(), vodCases(), accountCases(), userCases(), commerceCases(), contentCases(),
	} {
		out = append(out, group...)
	}
	return out
}

// intPtr 取 *int：试看能力位要用指针区分"老后端没下发（null）"与"下发了 0"。
func intPtr(v int) *int { return &v }

func TestContract(t *testing.T) {
	// 按域聚合：一个域一个文件，内容是 { <action>: <data> }。
	// 一接口一文件会把 git diff 炸成几十条，改个公共字段要动 60 多个文件。
	byDomain := make(map[string]map[string]any)
	seen := make(map[string]bool)
	for _, c := range allCases() {
		if seen[c.file] {
			t.Fatalf("用例 %s 重复，一个接口只留一份快照", c.file)
		}
		seen[c.file] = true

		// 反解断言用 marshal 结果做，不读快照文件——-update 时聚合文件可能还不存在
		checkRoundTrip(t, c, mustMarshal(t, c.value))

		domain, action := splitFixture(c.file)
		if byDomain[domain] == nil {
			byDomain[domain] = make(map[string]any)
		}
		byDomain[domain][action] = c.value
	}

	domains := make([]string, 0, len(byDomain))
	for d := range byDomain {
		domains = append(domains, d)
	}
	sort.Strings(domains)

	for _, domain := range domains {
		t.Run(domain, func(t *testing.T) {
			got := mustMarshal(t, byDomain[domain])
			path := filepath.Join("testdata", "contract", domain+".json")
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatalf("%s：写快照失败：%v", domain, err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%s：读取快照失败：%v", domain, err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s 域的 struct 与快照不一致，字段被改名/改类型了：\n%s",
					domain, diffJSON(want, got))
			}
		})
	}
}

// contractDomains 是后端注册的接口域，用来把用例文件名切成「域 + action」。
// 精确相等的先匹配，所以 v1.vod 不会抢走 v1.vod.detail。
var contractDomains = []string{ //nolint:gochecknoglobals // 只读查找表
	"api.danmaku",
	"v1.ad", "v1.auth", "v1.comment", "v1.gbook", "v1.main",
	"v1.topic", "v1.upload", "v1.user", "v1.vod", "v1.zhibo",
}

// splitFixture 把 v1.main.hot 拆成 (v1.main, hot)；
// 没有 action 段的裸域接口（v1.vod、v1.zhibo）用域名最后一段当 key。
func splitFixture(name string) (domain, action string) {
	for _, d := range contractDomains {
		if name == d {
			return d, d[strings.LastIndex(d, ".")+1:]
		}
		if strings.HasPrefix(name, d+".") {
			return d, name[len(d)+1:]
		}
	}
	return name, name
}

// checkRoundTrip 把快照反解进 value 同类型，再序列化一次，必须与原快照逐字节相同。
func checkRoundTrip(t *testing.T, c contractCase, want []byte) {
	t.Helper()
	if c.probe == nil {
		return
	}
	typ := reflect.TypeOf(c.probe).Elem()
	decoded := reflect.New(typ)
	if err := json.Unmarshal(want, decoded.Interface()); err != nil {
		t.Fatalf("%s：快照无法反解回 %s：%v", c.file, typ, err)
	}
	back := mustMarshal(t, decoded.Elem().Interface())
	if !bytes.Equal(back, want) {
		t.Fatalf("%s：反解后重新序列化与快照不一致（有字段被 omitempty 吃掉）：\n%s",
			c.file, diffJSON(want, back))
	}
}

// mustMarshal 是快照的唯一编码方式：2 空格缩进 + 行尾换行，与仓库里其它 JSON 一致。
func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	return append(raw, '\n')
}

// diffJSON 逐行比两份快照，指出前几处不同：行号 + 两侧原文。
// 字段改名、类型变化、顺序变化都能直接在测试输出里看出来。
func diffJSON(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	var b strings.Builder
	shown := 0
	for i := 0; i < len(w) || i < len(g); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl == gl {
			continue
		}
		fmt.Fprintf(&b, "  第 %d 行\n    快照: %q\n    实际: %q\n", i+1, wl, gl)
		shown++
		if shown >= maxDiffLines {
			break
		}
	}
	if shown == 0 {
		return "  内容长度不同但没有逐行差异"
	}
	return b.String()
}

// TestContractFixturesInSync 拦住"只改一边"：Go 侧 testdata 是唯一来源，
// Kotlin 侧副本必须逐字节一致。客户端仓库单独检出时（目录不存在）跳过。
func TestContractFixturesInSync(t *testing.T) {
	// -run TestContract 会连本条一起命中（前缀匹配），刚 -update 过时客户端副本
	// 必然还没同步，这里跳过，别让文档里那条命令以失败收场。
	if *update {
		t.Skip("刚用 -update 重写过快照：跑 scripts/sync-contract.sh 同步到客户端后再验")
	}
	server, err := contractFixtures.ReadDir("testdata/contract")
	if err != nil {
		t.Fatalf("读取 Go 侧快照目录失败：%v", err)
	}
	client, err := os.ReadDir(clientContractDir)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skip("客户端快照目录不存在（客户端可能单独检出）；改过快照请手动跑 scripts/sync-contract.sh")
		}
		t.Fatalf("读取客户端快照目录失败：%v", err)
	}
	pending := make(map[string]bool, len(client))
	for _, e := range client {
		if !e.IsDir() {
			pending[e.Name()] = true
		}
	}
	for _, e := range server {
		if e.IsDir() {
			continue
		}
		if !pending[e.Name()] {
			t.Errorf("客户端缺少快照 %s：跑 scripts/sync-contract.sh", e.Name())
			continue
		}
		delete(pending, e.Name())
		compareFixture(t, e.Name())
	}
	for name := range pending {
		t.Errorf("客户端多出快照 %s：Go 侧才是唯一来源，补 Go 用例或删掉它", name)
	}
}

// compareFixture 比一对同名快照的字节内容。
func compareFixture(t *testing.T, name string) {
	t.Helper()
	want, err := contractFixtures.ReadFile("testdata/contract/" + name)
	if err != nil {
		t.Fatalf("读取 Go 侧快照 %s 失败：%v", name, err)
	}
	got, err := os.ReadFile(filepath.Join(clientContractDir, name))
	if err != nil {
		t.Fatalf("读取客户端快照 %s 失败：%v", name, err)
	}
	if !bytes.Equal(want, got) {
		t.Errorf("快照 %s 与客户端副本不一致：跑 scripts/sync-contract.sh\n%s", name, diffJSON(want, got))
	}
}
