package handlers

import "net/http"

// buildContentTable 首页装修 / 内容 / 交易 / 用户相关的路由。
func buildContentTable(r *AdminRouter) map[string]map[string]AdminHandler {
	out := buildHomeAndVodTable(r)
	for k, v := range buildTradeAndCommunityTable(r) {
		out[k] = v
	}
	return out
}

func buildHomeAndVodTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"home/banners":    {http.MethodGet: r.home.ListBanners, http.MethodPost: r.home.SaveBanner},
		"home/blocks":     {http.MethodGet: r.home.ListBlocks, http.MethodPost: r.home.SaveBlock},
		"home/links":      {http.MethodGet: r.home.ListLinks, http.MethodPost: r.home.SaveLink},
		"settings":        {http.MethodGet: r.home.ListSettings, http.MethodPut: r.home.SaveSettings},
		"trailer/config":  {http.MethodGet: r.trailer.Config, http.MethodPost: r.trailer.SaveConfig},
		"trailer/assets":  {http.MethodGet: r.trailer.Assets},
		"trailer/cutout":  {http.MethodPost: r.trailer.SaveCutout},
		"trailer/pick":    {http.MethodPost: r.trailer.SavePick},
		"trailer/reorder": {http.MethodPost: r.trailer.ReorderPicks},
		"upload":          {http.MethodPost: r.Upload},
		"uploads": {
			http.MethodGet:    r.ListUploads,
			http.MethodDelete: r.DeleteUpload,
		},
		"vods":             {http.MethodGet: r.vod.Search},
		"vods/list":        {http.MethodGet: r.manage.ListVods},
		"vods/detail":      {http.MethodGet: r.manage.VodDetail},
		"vods/update":      {http.MethodPost: r.manage.UpdateVod},
		"vods/delete":      {http.MethodPost: r.manage.DeleteVods},
		"topics":           {http.MethodGet: r.ops.ListTopics, http.MethodPost: r.ops.SaveTopic},
		"live/groups":      {http.MethodGet: r.ops.ListLiveGroups, http.MethodPost: r.ops.SaveLiveGroup},
		"live":             {http.MethodGet: r.ops.ListLives, http.MethodPost: r.ops.SaveLive},
		"messages":         {http.MethodGet: r.ops.ListMessages, http.MethodPost: r.ops.SaveMessage},
		"versions":         {http.MethodGet: r.ops.ListVersions, http.MethodPost: r.ops.SaveVersion},
		"versions/inspect": {http.MethodGet: r.ops.InspectVersionStatus, http.MethodPost: r.ops.InspectVersion},
	}
}

func buildTradeAndCommunityTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"orders":              {http.MethodGet: r.manage.ListOrders},
		"orders/status":       {http.MethodPost: r.manage.SetOrderStatus},
		"orders/export":       {http.MethodGet: r.manage.ExportOrders},
		"orders/force-settle": {http.MethodPost: r.manage.ForceSettle},
		"refunds":             {http.MethodGet: r.refund.ListRefunds},
		"refunds/request":     {http.MethodPost: r.refund.RequestRefund},
		"refunds/confirm":     {http.MethodPost: r.refund.ConfirmRefund},
		"reconcile":           {http.MethodGet: r.reconcile.ListDiffs},
		"reconcile/run":       {http.MethodPost: r.reconcile.RunReconcile},
		"withdraws":           {http.MethodGet: r.manage.ListWithdraws},
		"withdraws/export":    {http.MethodGet: r.manage.ExportWithdraws},
		"withdraws/review":    {http.MethodPost: r.manage.ReviewWithdraw},
		"users":               {http.MethodGet: r.manage.ListUsers, http.MethodPost: r.manage.UpdateUser},
		"users/detail":        {http.MethodGet: r.manage.UserDetail},
		"categories":          {http.MethodGet: r.catalog.ListCategories, http.MethodPost: r.catalog.SaveCategory},
		"groups":              {http.MethodGet: r.catalog.ListGroups, http.MethodPost: r.catalog.SaveGroup},
		"groups/defaults":     {http.MethodPost: r.catalog.SaveGroupDefaults},
		"plans":               {http.MethodGet: r.catalog.ListPlans, http.MethodPost: r.catalog.SavePlan},
		"tasks":               {http.MethodGet: r.tasks.List, http.MethodPost: r.tasks.Save},
		"tasks/status":        {http.MethodPost: r.tasks.SetStatus},
		"players":             {http.MethodGet: r.catalog.ListPlayers, http.MethodPost: r.catalog.SavePlayer},
		"danmaku":             {http.MethodGet: r.catalog.ListDanmaku, http.MethodPost: r.catalog.SetDanmakuStatus},
		"comments":            {http.MethodGet: r.catalog.ListComments, http.MethodPost: r.catalog.SetCommentStatus},
		"gbook":               {http.MethodGet: r.catalog.ListGbook, http.MethodPost: r.catalog.SetGbookStatus},
		"danmaku/status":      {http.MethodPost: r.catalog.SetDanmakuStatus},
		"danmaku/delete":      {http.MethodPost: r.catalog.DeleteDanmakuBatch},
		"comments/status":     {http.MethodPost: r.catalog.SetCommentStatus},
		"gbook/status":        {http.MethodPost: r.catalog.SetGbookStatus},
		"cards":               {http.MethodGet: r.commerce.ListCards, http.MethodPost: r.commerce.GenerateCards},
		"cards/status":        {http.MethodPost: r.commerce.SetCardStatus},
		"cards/void":          {http.MethodPost: r.commerce.VoidCard},
		"cards/export":        {http.MethodGet: r.commerce.ExportCards},
		"paychannels":         {http.MethodGet: r.commerce.ListPayChannels, http.MethodPost: r.commerce.SavePayChannel},
		"paynotify":           {http.MethodGet: r.commerce.PayNotify, http.MethodPost: r.commerce.SavePayNotify},
	}
}

// buildSystemTable 概览 / 采集 / 定时任务 / 管理员相关的路由。
func buildSystemTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"session":               {http.MethodGet: r.sessionInfo},
		"whoami":                {http.MethodGet: r.whoami},
		"overview":              {http.MethodGet: r.manage.Overview},
		"overview/trend":        {http.MethodGet: r.manage.Trend},
		"overview/orders-trend": {http.MethodGet: r.manage.OrdersTrend},
		"overview/regions":      {http.MethodGet: r.manage.Regions},
		"cron":                  {http.MethodGet: r.cron.List, http.MethodPost: r.cron.Save},
		"cron/run":              {http.MethodPost: r.cron.RunNow},
		// 横版海报补图：采集站不下发横图，按片名去 TMDB 反查。
		// 状态就是队列（vod.backdrop_state），开始/停止只翻一个标志位，不用第二套存储。
		"backdrop/status":     {http.MethodGet: r.backdrop.Status},
		"backdrop/config":     {http.MethodPost: r.backdrop.SaveConfig},
		"backdrop/run":        {http.MethodPost: r.backdrop.Run},
		"backdrop/stop":       {http.MethodPost: r.backdrop.Stop},
		"backdrop/log":        {http.MethodGet: r.backdrop.Log},
		"backdrop/reset":      {http.MethodPost: r.backdrop.Reset},
		"backdrop/one":        {http.MethodPost: r.backdrop.Once},
		"adminusers":          {http.MethodGet: r.adminUsers.List, http.MethodPost: r.adminUsers.Create},
		"adminusers/password": {http.MethodPost: r.adminUsers.ResetPassword},
		"adminusers/status":   {http.MethodPost: r.adminUsers.SetStatus},
		// 当前登录账号的两步验证：GET 取状态/临时 secret，POST 启用，DELETE 用口令关闭。
		"totp":                {http.MethodGet: r.totpStatus, http.MethodPost: r.enableTOTP, http.MethodDelete: r.disableTOTP},
		"collect/sources":     {http.MethodGet: r.collect.ListSources, http.MethodPost: r.collect.SaveSource},
		"collect/jobs":        {http.MethodGet: r.collect.ListJobs},
		"collect/binds":       {http.MethodGet: r.collect.ListBinds, http.MethodPost: r.collect.SaveBind},
		"collect/binds/clear": {http.MethodPost: r.collect.ClearBinds},
		// 同源别名：列表 + 撤销（promote 回原作品 / new_vod 拆成新作品）。
		"collect/aliases":      {http.MethodGet: r.collect.ListAliases},
		"collect/aliases/undo": {http.MethodPost: r.collect.UndoAlias},
		// 合并预检（只读计划）与执行（队列暂停 + 在途为 0 + 命名锁）。
		"collect/merge/preflight":         {http.MethodPost: r.collect.MergePreflight},
		"collect/merge":                   {http.MethodPost: r.collect.MergeApply},
		"collect/merge/split":             {http.MethodPost: r.collect.MergeSplit},
		"collect/renumber":                {http.MethodPost: r.collect.RenumberVod},
		"collect/merge-candidates":        {http.MethodGet: r.collect.MergeCandidates},
		"collect/merge-candidates/reject": {http.MethodPost: r.collect.RejectMergeCandidate},
		"collect/merge-audits":            {http.MethodGet: r.collect.MergeAudits},
		"collect/types":                   {http.MethodGet: r.collect.SourceTypes},
		"collect/preview":                 {http.MethodGet: r.collect.SourcePreview},
		"collect/queue":                   {http.MethodGet: r.collect.QueueLog},
		"collect/queue/pause":             {http.MethodPost: r.collect.PauseQueue},
		"collect/queue/clear":             {http.MethodPost: r.collect.ClearQueue},
		// 当前任务 / 停止 / 日志 / 断点续采：状态一律读 collect_job，Redis 只提供队列长度与暂停位。
		"collect/current":      {http.MethodGet: r.collect.Current},
		"collect/active":       {http.MethodGet: r.collect.Active},
		"collect/queue/cancel": {http.MethodPost: r.collect.CancelQueue},
		"collect/resume":       {http.MethodPost: r.collect.ResumeJob},
		"collect/logs":         {http.MethodGet: r.collect.JobLogs},
		// 连通性测试：探测源站支持的格式（JSON / XML）并回一份分类预览。
		// 单独一条路由而不是塞进 collect/sources，是因为它要打外网、
		// 会被运营反复点，语义上属于"操作"而不是"读资源"。
		"collect/sources/test": {http.MethodPost: r.collect.TestSource},
		"collect/status":       {http.MethodGet: r.collectStatus},
		"collect/enqueue":      {http.MethodPost: r.collectEnqueue},
		// 批量入队：按源分类逐个入队 / 按页码区间分片，供并发采集使用
		"collect/enqueue-types": {http.MethodPost: r.collect.EnqueueByTypes},
		"collect/enqueue-range": {http.MethodPost: r.collect.EnqueueRange},
	}
}

// buildAssistantTable 是助手专属路由：模型开关、问答与密钥（密钥单独端点）。
func buildAssistantTable(r *AdminRouter) map[string]map[string]AdminHandler {
	return map[string]map[string]AdminHandler{
		"assistant/chat":            {http.MethodPost: r.home.AssistantChat},
		"assistant/llm-key":         {http.MethodGet: r.home.GetLLMKey, http.MethodPut: r.home.SaveLLMKey},
		"assistant/web-search-key":  {http.MethodGet: r.home.GetWebSearchKey, http.MethodPut: r.home.SaveWebSearchKey},
		"assistant/llm-models":      {http.MethodGet: r.home.GetLLMModels},
		"assistant/wishlist":        {http.MethodGet: r.home.ListWishlist},
		"assistant/wishlist/status": {http.MethodPost: r.home.SetWishlistStatus},
		"assistant/wishlist/delete": {http.MethodPost: r.home.DeleteWishlist},
		"assistant/wishlist/clear":  {http.MethodPost: r.home.ClearWishlist},
	}
}
