package service

import (
	"context"
	"fmt"
)

// 手动点名补图：运营给一部片的 TMDB 页面链接（或 tv:1399），直接按 id 取横图。
//
// 单独一个文件是因为 backdrop.go 已经贴着行数上限，而这块是"人工兜底"的独立职责：
// 它不走自动匹配的片名/年份规则，只负责解析链接、拉详情、写库。

// MatchOneRef 用人工指定的 TMDB 条目补一条横图。
//
// ref 可以是页面链接（https://www.themoviedb.org/tv/1399-game-of-thrones）
// 或者已经算好的 tv:1399 / movie:12345。
func (s *BackdropService) MatchOneRef(ctx context.Context, vodID int, ref string) (BackdropOneResult, error) {
	if vodID <= 0 {
		return BackdropOneResult{}, fmt.Errorf("service: 非法影片 id")
	}
	key := s.apiKeySnapshot()
	if key == "" {
		return BackdropOneResult{}, fmt.Errorf("service: 请先保存 TMDB API key")
	}
	kind, tmdbID, ok := ParseTMDBRef(ref)
	if !ok {
		return BackdropOneResult{}, fmt.Errorf("service: 认不出这个链接，请填 themoviedb.org 的 movie/tv 页面地址")
	}

	it, err := s.repo.BackdropVodByID(ctx, vodID)
	if err != nil {
		return BackdropOneResult{}, err
	}
	cand, err := s.tmdb.detail(ctx, key, kind, tmdbID)
	if err != nil {
		return BackdropOneResult{}, err
	}
	if cand.BackdropPath == "" {
		return BackdropOneResult{Title: candidateTitle(cand), Why: "指定条目没有横图"}, nil
	}

	url := tmdbImageBase + cand.BackdropPath
	target := tmdbRef(cand)
	if err := s.repo.MarkBackdropHit(ctx, it.ID, url, target); err != nil {
		return BackdropOneResult{}, err
	}
	s.appendLog(it.Name + "：按链接补图成功（" + candidateTitle(cand) + " · " + target + "）")
	s.refreshStats(ctx)
	return BackdropOneResult{Hit: true, URL: url, TMDB: target, Title: candidateTitle(cand)}, nil
}
