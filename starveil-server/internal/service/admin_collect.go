package service

import (
	"context"
	"fmt"
	"strings"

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

	ListCollectBinds(ctx context.Context, sourceID int) ([]mysql.CollectBindRow, error)
	BoundTypeIDs(ctx context.Context, sourceID int) (map[int]bool, error)
	SaveCollectBind(ctx context.Context, b mysql.CollectBindRow) error
	DeleteCollectBind(ctx context.Context, sourceID, sourceTypeID int) error
	ClearCollectBinds(ctx context.Context, sourceID int) (int64, error)
}

// AdminCollectService 承载采集域后台的校验与编排。
type AdminCollectService struct {
	repo AdminCollectRepo
}

// NewAdminCollectService 构造服务。
func NewAdminCollectService(repo AdminCollectRepo) *AdminCollectService {
	return &AdminCollectService{repo: repo}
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
	return nil
}

// DeleteBind 解绑：绑定由 source_id 与源分类 id 唯一确定。
func (s *AdminCollectService) DeleteBind(ctx context.Context, sourceID, sourceTypeID int) error {
	if err := s.repo.DeleteCollectBind(ctx, sourceID, sourceTypeID); err != nil {
		return fmt.Errorf("service: 删除采集绑定失败: %w", err)
	}
	return nil
}

// ClearBinds 清空某个采集源的全部绑定，返回删除条数。
func (s *AdminCollectService) ClearBinds(ctx context.Context, sourceID int) (int64, error) {
	n, err := s.repo.ClearCollectBinds(ctx, sourceID)
	if err != nil {
		return 0, fmt.Errorf("service: 清空采集绑定失败: %w", err)
	}
	return n, nil
}

// 编译期断言。
var _ AdminCollectRepo = (*mysql.AdminOpsRepo)(nil)
