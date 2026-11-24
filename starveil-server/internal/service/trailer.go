package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 预告模块配置键。键必须先在迁移里落库（SaveSettings 只接受库里已有的键）。
const (
	keyTrailerMode     = "trailer_matting_mode"
	keyTrailerProvider = "trailer_matting_provider"
	keyTrailerAK       = "trailer_matting_access_key"
	keyTrailerSecret   = "trailer_matting_secret"
	keyTrailerEndpoint = "trailer_matting_endpoint"
	// 预告板块取片的分类（逗号分隔），与首页 FilmFilter 共用同一行配置。
	keyTrailerTypeIDs = "filter_type_id"
)

// TrailerMode 是预告展示模式。
//
// matting：人物已从背景分离（透明 PNG），前端只做边缘羽化，观感是"人物浮在板块里"。
// plain：没有透明素材，前端用电影感底纹（全幅剧照 + 渐变压暗）保证不出硬边。
type TrailerMode string

const (
	TrailerModePlain   TrailerMode = "plain"
	TrailerModeMatting TrailerMode = "matting"
)

// 解析失败一律回落到 plain：没配好就不该假装能抠图，
// 否则前端会去找一张并不存在的透明图，最后整块空白。
func parseTrailerMode(v string) TrailerMode {
	if strings.EqualFold(strings.TrimSpace(v), string(TrailerModeMatting)) {
		return TrailerModeMatting
	}
	return TrailerModePlain
}

// TrailerConfig 是后台表单模型。密钥只回"是否已配置"，不回原值。
type TrailerConfig struct {
	Mode      TrailerMode `json:"mode"`
	Provider  string      `json:"provider"`
	AccessKey string      `json:"access_key"`
	HasSecret bool        `json:"has_secret"`
	Endpoint  string      `json:"endpoint"`
	// TypeIDs 是当前预告板块取片的分类，供后台提示"这些分类里的片才会出现"。
	TypeIDs []int `json:"type_ids"`
}

// TrailerAsset 是后台列表里的一行：片子信息 + 抠图状态。
type TrailerAsset struct {
	vod.Item
	Cutout string `json:"cutout"`
}

// TrailerService 负责预告板块的运营配置与透明主视觉。
type TrailerService struct {
	cutouts  *mysql.TrailerCutoutRepo
	settings SettingsStore
	vods     *mysql.VodRepo
}

// SettingsStore 是最小配置接口，便于测试替换。
type SettingsStore interface {
	ListSettings(ctx context.Context) ([]mysql.SettingPair, error)
	SaveSettings(ctx context.Context, pairs map[string]string) error
}

func NewTrailerService(cutouts *mysql.TrailerCutoutRepo, settings SettingsStore, vods *mysql.VodRepo) *TrailerService {
	return &TrailerService{cutouts: cutouts, settings: settings, vods: vods}
}

// Config 读配置。AcceptKey 明文回显是刻意的：它是 AccessKeyId（公开标识），
// 真正的密钥在 access secret 里，后者只回 has_secret。
func (s *TrailerService) Config(ctx context.Context) (TrailerConfig, error) {
	values, err := s.settingsMap(ctx)
	if err != nil {
		return TrailerConfig{}, err
	}
	return TrailerConfig{
		Mode:      parseTrailerMode(values[keyTrailerMode]),
		Provider:  strings.TrimSpace(values[keyTrailerProvider]),
		AccessKey: strings.TrimSpace(values[keyTrailerAK]),
		HasSecret: strings.TrimSpace(values[keyTrailerSecret]) != "",
		Endpoint:  strings.TrimSpace(values[keyTrailerEndpoint]),
		TypeIDs:   splitIDs(values[keyTrailerTypeIDs]),
	}, nil
}

// 允许从后台写入的键：新增配置项不用改代码，只要先落迁移。
var trailerConfigKeys = map[string]struct{}{
	keyTrailerMode:     {},
	keyTrailerProvider: {},
	keyTrailerAK:       {},
	keyTrailerSecret:   {},
	keyTrailerEndpoint: {},
}

var errTrailerKey = errors.New("service: 未知的预告配置项")

// SaveConfig 保存配置。密钥留空表示"不修改"——后台表单从不回显原值，
// 若把空串当新值写回去，运营打开页面点一次保存就会把密钥清掉。
func (s *TrailerService) SaveConfig(ctx context.Context, pairs map[string]string) error {
	clean := make(map[string]string, len(pairs))
	for k, v := range pairs {
		if _, ok := trailerConfigKeys[k]; !ok {
			return fmt.Errorf("%w: %s", errTrailerKey, k)
		}
		if k == keyTrailerSecret && strings.TrimSpace(v) == "" {
			continue
		}
		if k == keyTrailerMode {
			v = string(parseTrailerMode(v))
		}
		clean[k] = strings.TrimSpace(v)
	}
	if len(clean) == 0 {
		return errors.New("service: 没有要保存的配置")
	}
	if err := s.settings.SaveSettings(ctx, clean); err != nil {
		return fmt.Errorf("service: 保存预告配置失败: %w", err)
	}
	return nil
}

// Mode 供公开接口读取当前模式。
func (s *TrailerService) Mode(ctx context.Context) TrailerMode {
	values, err := s.settingsMap(ctx)
	if err != nil {
		return TrailerModePlain
	}
	return parseTrailerMode(values[keyTrailerMode])
}

// Cutouts 返回 预告分类下所有片的抠图：vod_id → url。
//
// 分类来自 setting.filter_type_id（与首页取片同一行配置），所以公开接口
// 不需要前端传任何参数——前端只按 vod_id 去查这张表。
func (s *TrailerService) Cutouts(ctx context.Context) (map[int]string, error) {
	values, err := s.settingsMap(ctx)
	if err != nil {
		return nil, err
	}
	return s.cutouts.ListByTypeIDs(ctx, splitIDs(values[keyTrailerTypeIDs]))
}

// Assets 是后台列表：预告分类下的片（含未上传）+ 已经绑定过抠图的片（不论分类）。
//
// 后者是必须的：运营可能通过「选片上传」给任意一部片配了透明图，
// 如果只按分类列，传完就消失，看起来像没传成功。去重按 vod_id。
func (s *TrailerService) Assets(ctx context.Context) ([]TrailerAsset, error) {
	values, err := s.settingsMap(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TrailerAsset, 0, trailerAssetLimit)
	seen := make(map[int]struct{}, trailerAssetLimit)

	typeIDs := splitIDs(values[keyTrailerTypeIDs])
	if len(typeIDs) > 0 {
		items, _, lerr := s.vods.List(ctx, vod.Filter{TypeIDs: typeIDs, Limit: trailerAssetLimit})
		if lerr != nil {
			return nil, fmt.Errorf("service: 读取预告片失败: %w", lerr)
		}
		ids := make([]int, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		cutouts, cerr := s.cutouts.List(ctx, ids)
		if cerr != nil {
			return nil, cerr
		}
		for _, it := range items {
			out = append(out, TrailerAsset{Item: it, Cutout: cutouts[it.ID]})
			seen[it.ID] = struct{}{}
		}
	}

	bound, err := s.cutouts.ListBound(ctx, trailerAssetLimit)
	if err != nil {
		return nil, err
	}
	for _, b := range bound {
		if _, ok := seen[b.VodID]; ok {
			continue
		}
		out = append(out, TrailerAsset{
			Item:   vod.Item{ID: b.VodID, Name: b.VodName, Year: b.Year, Poster: b.Poster, Backdrop: b.Backdrop},
			Cutout: b.URL,
		})
	}
	return out, nil
}

// TrailerCutoutInput 是"绑定一张抠图"的入参。
//
// 单独定义而不是直接用仓储层的 mysql.Cutout：transport 只该认识 service 的类型，
// 否则 handler 会为了一个结构体把 repo 包 import 进来，分层就破了。
type TrailerCutoutInput struct {
	VodID  int
	URL    string
	Source string
	Width  int
	Height int
}

// SaveCutout 记录一次抠图产物（人工上传或以后接 API 自动生成）。
func (s *TrailerService) SaveCutout(ctx context.Context, in TrailerCutoutInput) error {
	c := mysql.Cutout{VodID: in.VodID, URL: in.URL, Source: in.Source, Width: in.Width, Height: in.Height}
	if c.VodID <= 0 {
		return errors.New("service: 缺少影片 id")
	}
	if !strings.HasPrefix(c.URL, "/uploads/") {
		return errors.New("service: 抠图必须是本后台上传的图片")
	}
	return s.cutouts.Save(ctx, c)
}

func (s *TrailerService) ClearCutout(ctx context.Context, vodID int) error {
	return s.cutouts.Delete(ctx, vodID)
}

func (s *TrailerService) settingsMap(ctx context.Context) (map[string]string, error) {
	rows, err := s.settings.ListSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 读取配置失败: %w", err)
	}
	out := make(map[string]string, len(rows))
	for _, p := range rows {
		out[p.Key] = p.Value
	}
	return out, nil
}

// trailerAssetLimit 后台一次最多列这么多：预告位实际只用 5–10 部，
// 200 是给"分类里被误塞了很多片"留的余量。
const trailerAssetLimit = 200
