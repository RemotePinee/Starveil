package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 采集域后台：采集源、源分类绑定与采集任务历史。
//
// 地址校验放在服务层：采集源地址是 SSRF 的入口，协议白名单与内网字面量
// 在这里先挡一道，真正的拦截在抓取器的拨号阶段（见 collect.safedial）。

// AdminCollectRepo 是采集域后台读写契约。
type AdminCollectRepo interface {
	ListCollectSources(ctx context.Context) ([]mysql.CollectSourceRow, error)
	CollectSourceURL(ctx context.Context, id int) (string, error)
	SaveCollectSource(ctx context.Context, s mysql.CollectSourceRow) (int, error)
	DeleteCollectSource(ctx context.Context, id int) error
	ListCollectJobs(ctx context.Context, limit, offset int) ([]mysql.CollectJobRow, error)
	CollectJobsTotal(ctx context.Context) (int, error)
	// 运行期状态与断点续采（进度/心跳/日志）：与 collect_job / collect_checkpoint 同源。
	RunningJob(ctx context.Context) (*mysql.CollectJobRow, error)
	RunningJobs(ctx context.Context, limit int) ([]mysql.CollectJobRow, error)
	JobLogs(ctx context.Context, jobID int64, limit int) ([]mysql.CollectLogRow, error)
	LogJob(ctx context.Context, jobID int64, level, msg string) error
	MarkJobStatus(ctx context.Context, id int64, status, errText string) error
	InterruptStaleJobs(ctx context.Context, staleAfter time.Duration) (int64, error)
	ClaimResumeJob(ctx context.Context, id int64) (mysql.CollectJobRow, error)
	RevertQueuedJob(ctx context.Context, id int64, status, errText string) error
	CancelQueuedJobs(ctx context.Context) error
	ClearCheckpoint(ctx context.Context, sourceID int) error
	ListCheckpoints(ctx context.Context) ([]mysql.CollectCheckpointRow, error)

	ListCollectBinds(ctx context.Context, sourceID int) ([]mysql.CollectBindRow, error)
	BoundTypeIDs(ctx context.Context, sourceID int) (map[int]bool, error)
	BindStats(ctx context.Context, sourceID int) ([]mysql.BindStat, error)
	SaveCollectBind(ctx context.Context, b mysql.CollectBindRow) error
	DeleteCollectBind(ctx context.Context, sourceID, sourceTypeID int) error
	ClearCollectBinds(ctx context.Context, sourceID int) (int64, error)

	// 同源别名（duplicate 绑定）的只读列表与撤销：误判时后台要把内容放回来。
	ListAliases(ctx context.Context, primaryVodID, sourceID, limit, offset int) ([]mysql.AliasRow, int, error)
	UndoAlias(ctx context.Context, sourceSiteID int, sourceVodID, mode string) (int, error)

	// 合并预检：只读计划，apply 会在事务内重算指纹。
	MergePreflight(ctx context.Context, targetVodID int, mergedIDs []int) (mysql.MergePlan, error)
	MergeApply(ctx context.Context, targetVodID int, mergedIDs []int, fingerprint, requestID, operator string) (mysql.MergeResult, error)
	MergeSplit(ctx context.Context, mergeID int64, operator string) (int, error)
	ListMergeCandidates(ctx context.Context, kind, status string, limit, offset int) ([]mysql.MergeCandidateRow, int, error)
	ListMergeAudits(ctx context.Context, limit, offset int) ([]mysql.MergeAuditRow, int, error)
	RejectMergeCandidate(ctx context.Context, id int64, reason, operator string) error
	RenumberVod(ctx context.Context, vodID int) (mysql.RenumberResult, error)
}

const (
	bindStatsCacheTTL     = 15 * time.Second
	bindStatsCacheTimeout = 10 * time.Second
)

// AdminCollectService 承载采集域后台的校验与编排。
type AdminCollectService struct {
	repo           AdminCollectRepo
	bindStatsCache *ttlCache[int, []mysql.BindStat]
}

// NewAdminCollectService 构造服务。
func NewAdminCollectService(repo AdminCollectRepo) *AdminCollectService {
	return &AdminCollectService{
		repo:           repo,
		bindStatsCache: newBoundedTTLCache[int, []mysql.BindStat](bindStatsCacheTTL, bindStatsCacheTimeout, 32, time.Now),
	}
}

// InvalidateBindStats 主动失效分类绑定统计缓存。
func (s *AdminCollectService) InvalidateBindStats() {
	if s != nil {
		s.bindStatsCache.invalidateAll()
	}
}

// Sources 返回全部采集源。
func (s *AdminCollectService) Sources(ctx context.Context) ([]mysql.CollectSourceRow, error) {
	out, err := s.repo.ListCollectSources(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 采集源列表失败: %w", err)
	}
	return out, nil
}

// SaveSource 校验并保存采集源。
//
// 校验失败与写库失败都原样上抛：handler 把 err 的文案回给运营
// （"名称与地址不能为空"、"地址必须是 http(s)"），包一层前缀反而改了口径。
func (s *AdminCollectService) SaveSource(ctx context.Context, in mysql.CollectSourceRow) (int, error) {
	if in.APIURL == "" || in.Name == "" {
		return 0, fmt.Errorf("名称与地址不能为空")
	}
	if err := collect.ValidateSourceURL(in.APIURL); err != nil {
		return 0, err
	}
	// api_type 三态，0 是合法值（自动），不能再被"补默认"覆盖：
	// 苹果CMS 的 collect_type 留空就是自动（先 JSON 后 XML），补成 1 会强制走 XML。
	in.APIType = collect.NormalizeAPIType(in.APIType)
	if in.APIMid == 0 {
		in.APIMid = 1
	}
	if in.Status == "" {
		in.Status = "published"
	}
	/*
	 * cjflag 由 md5(采集地址) 算出来，不接受前端传值。
	 *
	 * 苹果CMS 里它就是这么生成的（Collect::check_flag 直接拿 md5($cjurl) 比对）。
	 * 运营手填一个 md5 只会填错，而绑定表的键前缀全靠它；地址变了 flag 必须跟着变，
	 * 否则旧绑定会错挂到新源上。
	 */
	in.Cjflag = collect.BindFlag(in.APIURL)
	if in.FilterType == 0 {
		in.FilterType = 1
	}
	if in.SyncPic == 0 {
		in.SyncPic = 1
	}
	return s.repo.SaveCollectSource(ctx, in)
}

// DeleteSource 删除采集源。
func (s *AdminCollectService) DeleteSource(ctx context.Context, id int) error {
	return s.repo.DeleteCollectSource(ctx, id)
}

// SourceURL 按 id 取采集源地址；不存在时返回 mysql.ErrNotFound。
func (s *AdminCollectService) SourceURL(ctx context.Context, id int) (string, error) {
	target, err := s.repo.CollectSourceURL(ctx, id)
	if err != nil {
		return "", fmt.Errorf("service: 读取采集源地址失败: %w", err)
	}
	return target, nil
}

// SourceByID 返回整行采集源；找不到返回 nil。
//
// 分类拉取与连通性测试都需要 api_url + api_type + collect_param 三件套，
// 只取地址的话调用方还得再查一次表。
func (s *AdminCollectService) SourceByID(ctx context.Context, id int) (*mysql.CollectSourceRow, error) {
	sources, err := s.repo.ListCollectSources(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 读取采集源失败: %w", err)
	}
	for i := range sources {
		if sources[i].ID == id {
			return &sources[i], nil
		}
	}
	return nil, nil
}

// SourceAPIURL 在采集源列表里找 id 对应的地址；找不到返回空串。
func (s *AdminCollectService) SourceAPIURL(ctx context.Context, id int) (string, error) {
	sources, err := s.repo.ListCollectSources(ctx)
	if err != nil {
		return "", fmt.Errorf("service: 读取采集源失败: %w", err)
	}
	for _, src := range sources {
		if src.ID == id {
			return src.APIURL, nil
		}
	}
	return "", nil
}

// Jobs 返回一页采集任务历史（limit 由仓库归一到 10）。
func (s *AdminCollectService) Jobs(ctx context.Context, limit, offset int) ([]mysql.CollectJobRow, error) {
	out, err := s.repo.ListCollectJobs(ctx, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("service: 采集任务列表失败: %w", err)
	}
	return out, nil
}

// JobsTotal 返回采集任务总条数，供分页用。
func (s *AdminCollectService) JobsTotal(ctx context.Context) (int, error) {
	n, err := s.repo.CollectJobsTotal(ctx)
	if err != nil {
		return 0, fmt.Errorf("service: 统计采集任务失败: %w", err)
	}
	return n, nil
}

// Binds 列出某个采集源的分类绑定（sourceID 为 0 时列全部）。
// BoundTypeIDs 返回该采集源已绑定本地分类的源分类集合。
//
// 预览页用它给每条打「已绑/未绑」：没绑的条目采集时会被 worker 直接跳过，
// 提前告诉运营比让他采完发现少了一大半更清楚。
func (s *AdminCollectService) BoundTypeIDs(ctx context.Context, sourceID int) (map[int]bool, error) {
	out, err := s.repo.BoundTypeIDs(ctx, sourceID)
	if err != nil {
		return nil, fmt.Errorf("service: 读取分类绑定失败: %w", err)
	}
	return out, nil
}

func (s *AdminCollectService) Binds(ctx context.Context, sourceID int) ([]mysql.CollectBindRow, error) {
	out, err := s.repo.ListCollectBinds(ctx, sourceID)
	if err != nil {
		return nil, fmt.Errorf("service: 查询采集绑定失败: %w", err)
	}
	return out, nil
}

// SaveBind 保存一条绑定；local_type_id <= 0 视为解绑。
func (s *AdminCollectService) SaveBind(ctx context.Context, in mysql.CollectBindRow) error {
	in.Cjflag = strings.TrimSpace(in.Cjflag)
	in.SourceTypeName = strings.TrimSpace(in.SourceTypeName)
	if err := s.repo.SaveCollectBind(ctx, in); err != nil {
		return fmt.Errorf("service: 保存采集绑定失败: %w", err)
	}
	s.InvalidateBindStats()
	return nil
}

// DeleteBind 解绑：绑定由 source_id 与源分类 id 唯一确定。
func (s *AdminCollectService) DeleteBind(ctx context.Context, sourceID, sourceTypeID int) error {
	if err := s.repo.DeleteCollectBind(ctx, sourceID, sourceTypeID); err != nil {
		return fmt.Errorf("service: 删除采集绑定失败: %w", err)
	}
	s.InvalidateBindStats()
	return nil
}

// ClearBinds 清空某个采集源的全部绑定，返回删除条数。
func (s *AdminCollectService) ClearBinds(ctx context.Context, sourceID int) (int64, error) {
	n, err := s.repo.ClearCollectBinds(ctx, sourceID)
	if err != nil {
		return 0, fmt.Errorf("service: 清空采集绑定失败: %w", err)
	}
	s.InvalidateBindStats()
	return n, nil
}

// staleRunningAfter 是判定"任务已中断"的静默时长。
//
// 比两次心跳间隔宽很多：单页抓取最坏 20s 加一次重试，取 5 分钟足够，
// 又不会把真的慢任务误杀。
const staleRunningAfter = 5 * time.Minute

// RunningJob 返回当前运行中的采集任务；没有则 nil。
//
// 采集页的"当前任务 / 进度"只读这一处：Redis 里那份 last 快照只在任务结束时写，
// 运行期间读它永远是上一次的结果（页面表现为"入库 0"，和实际差几千条）。
// 顺手把"心跳早就停了却还挂着 running"的任务收尾，避免页面显示幽灵任务。
func (s *AdminCollectService) RunningJob(ctx context.Context) (*mysql.CollectJobRow, error) {
	if _, err := s.repo.InterruptStaleJobs(ctx, staleRunningAfter); err != nil {
		return nil, fmt.Errorf("service: 收尾中断任务失败: %w", err)
	}
	job, err := s.repo.RunningJob(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 查询运行中任务失败: %w", err)
	}
	return job, nil
}

// RunningJobs 返回所有运行中的任务，供日志标签并行查看。
func (s *AdminCollectService) RunningJobs(ctx context.Context, limit int) ([]mysql.CollectJobRow, error) {
	out, err := s.repo.RunningJobs(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 查询运行中任务失败: %w", err)
	}
	return out, nil
}

// BindStats 返回每个源分类的绑定与已入库数量（15 秒 SWR 缓存，供批量入队面板展示）。
func (s *AdminCollectService) BindStats(ctx context.Context, sourceID int) ([]mysql.BindStat, error) {
	out, err := s.bindStatsCache.getStale(ctx, sourceID, func(c context.Context) ([]mysql.BindStat, error) {
		return s.repo.BindStats(c, sourceID)
	})
	if err != nil {
		return nil, fmt.Errorf("service: 查询分类绑定统计失败: %w", err)
	}
	return slices.Clone(out), nil
}

// JobLogs 返回某个任务的日志（与 collect_job 状态同源）。
func (s *AdminCollectService) JobLogs(ctx context.Context, jobID int64, limit int) ([]mysql.CollectLogRow, error) {
	out, err := s.repo.JobLogs(ctx, jobID, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 读取采集日志失败: %w", err)
	}
	return out, nil
}

// LogJob 追加一条操作或运行日志。
func (s *AdminCollectService) LogJob(ctx context.Context, jobID int64, level, msg string) error {
	return s.repo.LogJob(ctx, jobID, level, msg)
}

// Checkpoints 返回当前所有活跃断点（已自动排除删除源与完成任务）。
func (s *AdminCollectService) Checkpoints(ctx context.Context) ([]mysql.CollectCheckpointRow, error) {
	out, err := s.repo.ListCheckpoints(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 读取采集断点失败: %w", err)
	}
	return out, nil
}

// ClearCheckpoint 手动重采时清理该源的旧断点。
func (s *AdminCollectService) ClearCheckpoint(ctx context.Context, sourceID int) error {
	if sourceID <= 0 {
		return nil
	}
	return s.repo.ClearCheckpoint(ctx, sourceID)
}

// ClaimResumeJob 原子锁定并校验一条可续采任务，越界或状态不符时返回 InvalidInput。
func (s *AdminCollectService) ClaimResumeJob(ctx context.Context, jobID int64) (mysql.CollectJobRow, error) {
	if jobID <= 0 {
		return mysql.CollectJobRow{}, invalidInput("非法任务 id")
	}
	row, err := s.repo.ClaimResumeJob(ctx, jobID)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.CollectJobRow{}, invalidInput("采集任务不存在")
	}
	if errors.Is(err, mysql.ErrResumeNotAllowed) {
		return mysql.CollectJobRow{}, invalidInput("仅已失败或已取消的任务支持断点续采")
	}
	if err != nil {
		return mysql.CollectJobRow{}, fmt.Errorf("service: 锁定续采任务失败: %w", err)
	}
	if row.PageLimit > 0 && row.NextPage > max(row.PageFrom, 1)+row.PageLimit-1 {
		_ = s.repo.RevertQueuedJob(ctx, row.ID, "done", "")
		_ = s.repo.ClearCheckpoint(ctx, row.SourceID)
		return mysql.CollectJobRow{}, invalidInput("该任务目标页数已全部完成，无需续采")
	}
	if err := collect.ValidateSourceURL(row.SourceURL); err != nil {
		_ = s.repo.RevertQueuedJob(ctx, row.ID, "failed", err.Error())
		return mysql.CollectJobRow{}, invalidInput("%v", err)
	}
	return row, nil
}

// RevertQueuedJob 入队失败时回滚 queued 状态。
func (s *AdminCollectService) RevertQueuedJob(ctx context.Context, jobID int64, status, reason string) error {
	return s.repo.RevertQueuedJob(ctx, jobID, status, reason)
}

// CancelQueuedJobs 清空待采队列时同步把库里 queued 行标记为 canceled。
func (s *AdminCollectService) CancelQueuedJobs(ctx context.Context) error {
	return s.repo.CancelQueuedJobs(ctx)
}

// 编译期断言。
var _ AdminCollectRepo = (*mysql.AdminOpsRepo)(nil)
