package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台横版海报补图。
//
// 采集站标准接口只给竖版 poster（vod_pic），横版 backdrop 要按片名去 TMDB 反查。
// 这件事慢、会失败、要能中途停，所以做成常驻 worker + 库内状态机：
// vod.backdrop_state 既是进度也是队列，进程重启不会重做已经处理过的片子。
//
// 为什么不用 Redis/消息队列：待补集合随时可以从 vod 表算出来（分类、状态、tries 都是列），
// 队列只是这份数据的一份冗余；多一份冗余就多一种"队列说处理过、库里没写上"的状态。

// worker 的节奏与上限。
//
// 1200ms 是 TMDB 免费档的安全间隔（约 50 次/分钟）：再快就会被限流，
// 而限流返回的 429 会被记成一次失败，白烧重试次数。
const (
	backdropBatchSize       = 10
	backdropLogLimit        = 500
	backdropDefaultInterval = 1200 * time.Millisecond
	backdropMinInterval     = 200 * time.Millisecond
	backdropMaxInterval     = 60 * time.Second
	backdropIdleWait        = time.Second
	backdropErrorWait       = 5 * time.Second
)

// BackdropLogLine 是一条进度日志；n 自增，前端据此做增量拉取。
type BackdropLogLine struct {
	N   int    `json:"n"`
	T   string `json:"t"`
	Msg string `json:"msg"`
}

// BackdropStatus 是后台补图面板的一次快照，字段名即接口契约。
type BackdropStatus struct {
	Running    bool                `json:"running"`
	HasKey     bool                `json:"has_key"`
	KeyMasked  string              `json:"key_masked"`
	Categories []int               `json:"categories"`
	IntervalMS int                 `json:"interval_ms"`
	Stats      mysql.BackdropStats `json:"stats"`
	Log        []BackdropLogLine   `json:"log"`
}

// BackdropRepo 是补图状态的读写契约。
type BackdropRepo interface {
	PendingBackdrops(ctx context.Context, categories []int, limit int) ([]mysql.BackdropItem, error)
	MarkBackdropHit(ctx context.Context, id int, url, tmdbRef string) error
	MarkBackdropNoMatch(ctx context.Context, id int) error
	MarkBackdropFailed(ctx context.Context, id int) error
	BackdropStats(ctx context.Context, categories []int) (mysql.BackdropStats, error)
	ResetBackdropState(ctx context.Context, state int, categories []int) (int64, error)
	BackdropVodByID(ctx context.Context, id int) (mysql.BackdropItem, error)
}

// BackdropSettingsRepo 是配置读写契约（setting 表）。
type BackdropSettingsRepo interface {
	ListSettings(ctx context.Context) ([]mysql.SettingPair, error)
	SaveSettings(ctx context.Context, pairs map[string]string) error
}

// BackdropService 持有补图配置、运行标志、进度与日志缓冲。
//
// 状态全在一个互斥锁后面：worker 一轮要几秒到几十秒，后台同时在读状态、改配置、点停止，
// 用 atomic 拆成若干独立字段会出现"读到的 key 与分类不是同一次配置"的组合。
type BackdropService struct {
	repo     BackdropRepo
	settings BackdropSettingsRepo
	tmdb     *tmdbSearch
	log      *slog.Logger

	mu         sync.Mutex
	running    bool
	refreshing bool
	apiKey     string
	categories []int
	interval   time.Duration
	stats      mysql.BackdropStats
	lines      []BackdropLogLine
	seq        int
}

// NewBackdropService 构造补图服务。
func NewBackdropService(repo BackdropRepo, settings BackdropSettingsRepo, logger *slog.Logger) *BackdropService {
	if logger == nil {
		logger = slog.Default()
	}
	return &BackdropService{
		repo:     repo,
		settings: settings,
		tmdb:     newTMDBSearch(),
		log:      logger,
		interval: backdropDefaultInterval,
		lines:    make([]BackdropLogLine, 0, backdropLogLimit),
	}
}

// Status 返回面板快照。
func (s *BackdropService) Status() BackdropStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return BackdropStatus{
		Running:    s.running,
		HasKey:     s.apiKey != "",
		KeyMasked:  maskBackdropKey(s.apiKey),
		Categories: append([]int{}, s.categories...),
		IntervalMS: int(s.interval / time.Millisecond),
		Stats:      s.stats,
		Log:        append([]BackdropLogLine{}, s.lines...),
	}
}

// Start 开始补图。没有 key 时拒绝：跑起来也只会每条都失败，白烧 tries。
func (s *BackdropService) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.apiKey == "" {
		s.mu.Unlock()
		return fmt.Errorf("service: 请先保存 TMDB API key")
	}
	if s.running {
		s.mu.Unlock()
		return nil
	}
	s.running = true
	s.mu.Unlock()

	s.appendLog("开始补图")
	s.persistRunning(ctx, true)
	return nil
}

// Stop 停止补图；worker 会在处理完当前这条后退出本轮。
func (s *BackdropService) Stop(ctx context.Context) {
	if s.finish(ctx) {
		s.appendLog("已停止补图")
	}
}

// ResetState 把「无匹配」或「失败」的片退回待补，让它们按当前规则再跑一遍。
//
// 匹配规则改过（清洗词表、校验松紧）就必须能重置，否则之前被误判的那批片永远
// 停在 state=2，改多少规则都不生效。只动状态，不清已补上的 backdrop。
func (s *BackdropService) ResetState(ctx context.Context, state int) (int64, error) {
	n, err := s.repo.ResetBackdropState(ctx, state, s.categories)
	if err != nil {
		return 0, err
	}
	label := "无匹配"
	if state == 3 {
		label = "失败"
	}
	s.appendLog(fmt.Sprintf("已重置 %d 条「%s」为待补", n, label))
	s.refreshStatsAsync(ctx)
	return n, nil
}

// BackdropOneResult 是「手动补单条」的结果，直接回给后台面板。
type BackdropOneResult struct {
	Hit   bool   `json:"hit"`
	URL   string `json:"url,omitempty"`
	TMDB  string `json:"tmdb,omitempty"`
	Title string `json:"title,omitempty"`
	Why   string `json:"why,omitempty"`
}

// MatchOne 对指定影片立即跑一次匹配并写库。
//
// 和自动队列的区别：不碰 backdrop_state、不计 tries。手动补是"我现在就要这一部"，
// 失败不该把它标成「无匹配」——那会让它从待补队列里消失，反而更补不到。
func (s *BackdropService) MatchOne(ctx context.Context, vodID int) (BackdropOneResult, error) {
	if vodID <= 0 {
		return BackdropOneResult{}, fmt.Errorf("service: 非法影片 id")
	}
	key := s.apiKeySnapshot()
	if key == "" {
		return BackdropOneResult{}, fmt.Errorf("service: 请先保存 TMDB API key")
	}
	it, err := s.repo.BackdropVodByID(ctx, vodID)
	if err != nil {
		return BackdropOneResult{}, err
	}
	name := cleanBackdropTitle(it.Name)
	if name == "" {
		return BackdropOneResult{Why: "片名为空或清洗后没有内容"}, nil
	}
	cands, err := s.tmdb.search(ctx, key, name)
	if err != nil {
		return BackdropOneResult{}, err
	}
	best, ok := matchBackdrop(cands, name, it.Year)
	if !ok {
		return BackdropOneResult{Why: "没有片名与年份都匹配的条目"}, nil
	}
	if best.BackdropPath == "" {
		return BackdropOneResult{Title: candidateTitle(best), Why: "命中条目，但它没有横图"}, nil
	}
	url := tmdbImageBase + best.BackdropPath
	ref := tmdbRef(best)
	if err := s.repo.MarkBackdropHit(ctx, it.ID, url, ref); err != nil {
		return BackdropOneResult{}, err
	}
	s.appendLog(it.Name + "：手动补图成功（" + candidateTitle(best) + " · " + ref + "）")
	s.refreshStatsAsync(ctx)
	return BackdropOneResult{Hit: true, URL: url, TMDB: ref, Title: candidateTitle(best)}, nil
}

// LogAfter 返回序号大于 after 的日志行。
//
// 用自增序号而不是"最后 N 条"：前端两次轮询之间可能积压多条，
// 靠 n 做增量拉取才不会漏。重启后序号从头开始，前端看到 n 回退会自然重拉。
func (s *BackdropService) LogAfter(after int) []BackdropLogLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]BackdropLogLine, 0, len(s.lines))
	for _, l := range s.lines {
		if l.N > after {
			out = append(out, l)
		}
	}
	return out
}

// Run 是常驻 worker 主循环。
//
// 停止、重启、改分类都只影响"下一轮取什么"，没有需要清理的中间状态：
// 这也是把队列交给 vod.backdrop_state 换来的好处。
func (s *BackdropService) Run(ctx context.Context) {
	for {
		if !sleepBackdrop(ctx, backdropIdleWait) {
			return
		}
		if !s.isRunning() {
			continue
		}
		if err := s.round(ctx); err != nil {
			s.appendLog("本轮取待补列表失败：" + err.Error())
			if !sleepBackdrop(ctx, backdropErrorWait) {
				return
			}
		}
	}
}

// round 处理一批。返回 error 只用于"整轮作废"的情况（取列表失败）。
func (s *BackdropService) round(ctx context.Context) error {
	items, err := s.repo.PendingBackdrops(ctx, s.categorySnapshot(), backdropBatchSize)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		// 队列空了就自动停：继续空转只会每秒查一次库、把日志刷满。
		// 下次点"开始"会重新扫一遍，期间人工换过图或新采的片子都能被补上。
		if s.finish(ctx) {
			s.appendLog("没有待补的影片，已自动停止")
		}
		return nil
	}

	var hit, noMatch, failed int
	for i, it := range items {
		if !s.isRunning() {
			break
		}
		switch s.processOne(ctx, it) {
		case backdropHit:
			hit++
		case backdropNoMatch:
			noMatch++
		case backdropFailed:
			failed++
		}
		// 最后一条之后不用再等：等待只为了不把 TMDB 打限流。
		if i < len(items)-1 && !sleepBackdrop(ctx, s.intervalSnapshot()) {
			return nil
		}
	}

	s.refreshStatsAsync(ctx)
	s.appendLog(fmt.Sprintf("本轮 %d 条：新增 %d，无匹配 %d，失败 %d", hit+noMatch+failed, hit, noMatch, failed))
	return nil
}

// processOne 处理一条片子：清洗片名 → 查 TMDB → 校验 → 写库。
func (s *BackdropService) processOne(ctx context.Context, it mysql.BackdropItem) backdropOutcome {
	name := cleanBackdropTitle(it.Name)
	if name == "" {
		s.markNoMatch(ctx, it.ID)
		s.appendLog(it.Name + "：片名为空或清洗后无内容，跳过")
		return backdropNoMatch
	}

	cands, err := s.tmdb.search(ctx, s.apiKeySnapshot(), name)
	if err != nil {
		s.markFailed(ctx, it.ID)
		s.appendLog(it.Name + "：请求失败（" + err.Error() + "）")
		if errors.Is(err, errBackdropKeyRejected) {
			// key 被拒是配置问题，不是网络抖动：继续跑只会把剩下每一条的
			// tries 各烧一次，然后一起落到"失败"。直接停，等人改 key。
			s.appendLog("TMDB 拒绝了当前 API key，已停止补图，请更正后重新开始")
			s.finish(ctx)
			return backdropFailed
		}
		return backdropFailed
	}

	best, ok := matchBackdrop(cands, name, it.Year)
	if !ok {
		s.markNoMatch(ctx, it.ID)
		s.appendLog(it.Name + "：无匹配")
		return backdropNoMatch
	}
	if best.BackdropPath == "" {
		s.markNoMatch(ctx, it.ID)
		s.appendLog(it.Name + "：命中《" + candidateTitle(best) + "》但没有横图")
		return backdropNoMatch
	}
	if err := s.repo.MarkBackdropHit(ctx, it.ID, tmdbImageBase+best.BackdropPath, tmdbRef(best)); err != nil {
		s.appendLog(it.Name + "：写库失败（" + err.Error() + "）")
		return backdropFailed
	}
	// 日志带上来源 id：误配时能直接拿它去 TMDB 页面核对，不用凭片名反查
	s.appendLog(it.Name + "：已补（" + candidateTitle(best) + " · " + tmdbRef(best) + "）")
	return backdropHit
}

// backdropOutcome 是一条片子的处理结果，用于本轮统计。
type backdropOutcome int

const (
	backdropSkipped backdropOutcome = iota
	backdropHit
	backdropNoMatch
	backdropFailed
)

func (s *BackdropService) markNoMatch(ctx context.Context, id int) {
	if err := s.repo.MarkBackdropNoMatch(ctx, id); err != nil {
		s.appendLog("写库失败（" + err.Error() + "）")
	}
}

func (s *BackdropService) markFailed(ctx context.Context, id int) {
	if err := s.repo.MarkBackdropFailed(ctx, id); err != nil {
		s.appendLog("写库失败（" + err.Error() + "）")
	}
}

// refreshStats 重算进度；失败只记日志，不影响补图本身。
func (s *BackdropService) refreshStats(ctx context.Context) {
	st, err := s.repo.BackdropStats(ctx, s.categorySnapshot())
	if err != nil {
		s.appendLog("刷新补图进度失败：" + err.Error())
		return
	}
	s.mu.Lock()
	s.stats = st
	s.mu.Unlock()
}

// finish 把运行标志落成停止并写回库；返回 true 表示确实是从运行切到停止。
func (s *BackdropService) finish(ctx context.Context) bool {
	s.mu.Lock()
	was := s.running
	s.running = false
	s.mu.Unlock()
	if !was {
		return false
	}
	s.persistRunning(ctx, false)
	return true
}

// appendLog 写一行进度日志。环形缓冲只服务"实时看进度"，
// 进程重启即清空——每条片子的状态已经落在 vod.backdrop_state 上，丢日志不影响正确性。
func (s *BackdropService) appendLog(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
	line := BackdropLogLine{N: s.seq, T: time.Now().Format("15:04:05"), Msg: msg}
	if len(s.lines) >= backdropLogLimit {
		// 覆盖最旧的一条：500 条足够覆盖一轮排查，再多人也不会往下翻。
		copy(s.lines, s.lines[1:])
		s.lines[len(s.lines)-1] = line
		return
	}
	s.lines = append(s.lines, line)
}

func (s *BackdropService) isRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *BackdropService) apiKeySnapshot() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.apiKey
}

func (s *BackdropService) categorySnapshot() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.categories...)
}

func (s *BackdropService) intervalSnapshot() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.interval
}

// sleepBackdrop 睡 d；ctx 结束时返回 false，让 worker 立刻退出。
func sleepBackdrop(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// 编译期断言。
var (
	_ BackdropRepo         = (*mysql.BackdropRepo)(nil)
	_ BackdropSettingsRepo = (*mysql.AdminHomeRepo)(nil)
)
