package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/quota"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/platform/geoip"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 账号域的业务错误：handler 据此映射 code。
var (
	// ErrBadCredentials 用户名或口令错误（对外统一文案，不区分是哪一个错）。
	ErrBadCredentials = errors.New("service: 用户名或口令错误")
	// ErrUsernameTaken 用户名已存在。
	ErrUsernameTaken = errors.New("service: 用户名已被占用")
	// ErrBanned 账号被封禁。
	ErrBanned = errors.New("service: 账号已被封禁")
	// ErrWeakInput 用户名/口令不合规。
	ErrWeakInput = errors.New("service: 用户名或口令不合规")
)

// 账号规则：新注册/重置密码下限 8 位；登录不查长度，兼容历史 6 位账号。
const (
	minUsernameLen = 3
	maxUsernameLen = 32
	minPasswordLen = 8
	maxPasswordLen = 64
)

// AccountRepo 是账号域仓库契约。
type AccountRepo interface {
	Credentials(ctx context.Context, username string) (account.Credentials, error)
	CredentialsByID(ctx context.Context, id int64) (account.Credentials, error)
	Profile(ctx context.Context, id int64, now time.Time) (account.Account, error)
	Create(ctx context.Context, in mysql.CreateAccountInput) (int64, error)
	UpdatePasswordHash(ctx context.Context, id int64, hash string) error
	TouchLogin(ctx context.Context, id int64, ip, region string, at time.Time) error
	UpdateNickname(ctx context.Context, id int64, nickname string) error

	AddFavorite(ctx context.Context, accountID int64, vodID int) error
	RemoveFavorites(ctx context.Context, accountID int64, vodIDs []int) error
	ListFavorites(ctx context.Context, accountID int64, page, limit int) ([]mysql.FavoriteItem, int, error)

	SaveProgress(ctx context.Context, accountID int64, p mysql.Progress) error
	GetProgress(ctx context.Context, accountID int64, vodID, episodeNo int) (mysql.Progress, error)
	ListProgress(ctx context.Context, accountID int64, limit int) ([]mysql.Progress, error)

	SignIn(ctx context.Context, accountID int64, day time.Time, points float64) (mysql.SignInResult, error)
	SignedToday(ctx context.Context, accountID int64, day time.Time) (bool, error)
	AddPoints(ctx context.Context, accountID int64, delta float64, reason, ref string) (float64, error)
	SettingInt(ctx context.Context, key string, def int) (int, error)
	AddViewSeconds(ctx context.Context, accountID int64, day time.Time, seconds int) (int, error)

	TodayViewSeconds(ctx context.Context, accountID int64, day time.Time) (int, error)
	AwardedToday(ctx context.Context, accountID int64, reason, day string) (bool, error)
	AwardOnce(ctx context.Context, accountID int64, points float64, reason, day string) (float64, bool, error)
	ListGroups(ctx context.Context) ([]mysql.GroupRow, error)
	Totals(ctx context.Context, accountID int64) (mysql.AccountTotals, error)
	// RedeemPlan 用积分兑换会员套餐：扣积分与按套餐天数加会员在同一事务里完成，
	// 返回兑换后的积分余额。
	RedeemPlan(ctx context.Context, accountID int64, plan mysql.PlanPrice, now time.Time) (float64, error)
	UpdateAvatar(ctx context.Context, accountID int64, url string) error
	SettingString(ctx context.Context, key, def string) (string, error)
	ListTasks(ctx context.Context) ([]mysql.TaskDef, error)
	TaskProgressToday(ctx context.Context, accountID int64, day string) (map[int]mysql.TaskProgress, error)
	SetTaskProgress(ctx context.Context, accountID int64, taskID int, action string, progress int, day string) error
	ClaimTask(ctx context.Context, accountID int64, taskID, points int, day string) (bool, float64, error)
	CreateSmsCode(ctx context.Context, phone, purpose string, ttl time.Duration, ip string) (string, error)
	VerifySmsCode(ctx context.Context, phone, purpose, code string) (bool, error)
	CountSmsToday(ctx context.Context, phone string, day time.Time) (int, error)
	FindOrCreateByDevice(ctx context.Context, token string) (int64, error)
	SessionSaltAndName(ctx context.Context, accountID int64) (string, string, error)
	ResetPassword(ctx context.Context, phone, hash string) (int64, error)
	CredentialsByPhone(ctx context.Context, phone string) (account.Credentials, error)
	// VerifySmsCodeGuarded 校验验证码并计失败次数，超限作废该码（防爆破）。
	VerifySmsCodeGuarded(ctx context.Context, phone, purpose, code string) (bool, error)
	// SmsBlocked 报告号码是否因爆破在拉黑期内。
	SmsBlocked(ctx context.Context, phone string) (bool, error)
	// DistinctSmsIPs 统计窗口内向同一号码索取验证码的不同 IP 数（告警用）。
	DistinctSmsIPs(ctx context.Context, phone string, since time.Time) (int, error)
	// ResetPasswordRotatingSalt 改密并轮换会话盐（改密即踢下线）。
	ResetPasswordRotatingSalt(ctx context.Context, phone, hash string) (int64, error)
	// RotateSessionSalt 轮换会话盐（登出）。
	RotateSessionSalt(ctx context.Context, accountID int64) error
	EpisodeURL(ctx context.Context, vodID, sourceIndex, episodeNo int) (string, error)
	// EpisodeLines 取同一集在所有线路上的记录（含 broken/退役），播放端据此自动换源。
	EpisodeLines(ctx context.Context, vodID, episodeNo int) ([]mysql.EpisodeLine, error)
	// ReportLineFailure 记录一次播放失败；达到阈值把该集置 broken。
	ReportLineFailure(ctx context.Context, vodID, sid, nid int) (mysql.EpisodeFailure, error)
	// InsertClientEvent 落客户端埋点（白名单与频控在 service）。
	InsertClientEvent(ctx context.Context, event string, vodID int, target, position, platform string) error
	// FirstEpisodeURL 取该片第一条可用地址（按播放源、集号排序），预告片用。
	FirstEpisodeURL(ctx context.Context, vodID int) (string, error)
	IsUnlocked(ctx context.Context, accountID int64, vodID, episodeNo int) (bool, error)
	// UnlockedEpisodes 一次取回该账号在这部片里已解锁的集号：详情页要一次判定
	// 几百集，逐集 IsUnlocked 等于把详情接口打成慢查询。
	UnlockedEpisodes(ctx context.Context, accountID int64, vodID int) ([]int, error)
	AddUnlock(ctx context.Context, accountID int64, vodID, episodeNo int, source string) error
	// UnlockWithPoints 扣积分解锁，返回三态而不是 (bool, 余额)：
	// 旧签名的 false 同时表示"已解锁"和"积分不足"，service 只能一律回
	// ErrInsufficientPoints——并发重试时用户明明没扣分、也已经能看，却被提示积分不足。
	UnlockWithPoints(ctx context.Context, accountID int64, vodID, episodeNo, cost int) (mysql.UnlockOutcome, float64, error)
	SsvSeen(ctx context.Context, transID string) (bool, error)
	RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error

	// PlanByID 取已上架套餐：下单定价的唯一来源（金额/天数/会员组都从这里来）。
	PlanByID(ctx context.Context, id int) (mysql.PlanPrice, error)
	CreateOrder(ctx context.Context, o mysql.OrderRow) (int64, error)
	ListOrders(ctx context.Context, accountID int64, page, limit int) ([]mysql.OrderRow, int, error)
	OrderByNo(ctx context.Context, orderNo string, accountID int64) (mysql.OrderRow, error)
	// OrderAmount 按单号取订单（不带账号过滤）：支付页由系统浏览器打开，没有登录态，
	// 只能凭单号定位。金额与渠道只用于拼收银台地址，不参与发放权益。
	OrderAmount(ctx context.Context, orderNo string) (mysql.PayOrder, error)
	PayChannels(ctx context.Context) ([]map[string]string, error)
	RedeemCard(ctx context.Context, accountID int64, cardNo, cardPwd string, now time.Time) (string, int, time.Time, error)
	CreateWithdraw(ctx context.Context, w mysql.WithdrawRow) (int64, error)
	ListWithdraws(ctx context.Context, accountID int64, limit int) ([]mysql.WithdrawRow, error)
}

// Session 是登录成功后要写给客户端的信息。
type Session struct {
	AccountID int64
	Username  string
	// UserCheck 是旧契约 cookie 值：md5(salt-username-id-)
	UserCheck string
	Profile   account.Account
}

// AccountService 承载账号域编排。
type AccountService struct {
	repo AccountRepo
	// geo 解析登录/注册 IP 的省级地区；允许为 nil（未配置 xdb 或文件缺失），
	// nil 时 region 写空串，注册与登录照常进行。
	geo *geoip.Resolver
	// guard 是频控器。允许为 nil（单测里不需要库），nil 时一律放行，
	// 生产装配一定会注入 MySQL 实现，见 cmd/api/main.go。
	guard *ratelimit.Limiter
	// cool 是「同一账号冷却」防线：评论 / 留言 / 弹幕 / 下单共用一套实现。
	// 与 guard 共用同一把 limiter，多一道冷却不需要再开一份存储连接。
	cool *ContentGuard
	// eventGuard 是埋点专用的 Redis 滑动窗口；nil 时事件直接丢弃（fail-closed）。
	eventGuard eventLimiter
	// payReady 判断支付通道是否配置完整；nil 表示不检查（单测与未接支付的装配）。
	// 不检查会在未配置时留下一堆 pending 单：用户点进收银台只看到「支付通道未配置」，
	// 半小时后又被关单机制收走——纯废数据，不如在下单前就拒。
	payReady func() bool
	now      func() time.Time
}

// IsMember 判定账号是否有会员权益；id<=0 直接 false。
func (s *AccountService) IsMember(ctx context.Context, id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	a, err := s.repo.Profile(ctx, id, s.now())
	if err != nil {
		return false, fmt.Errorf("service: 读取会员状态失败: %w", err)
	}
	return a.IsVIP, nil
}

// eventLimiter 是埋点限频的最小接口，便于单测注入。
type eventLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// SetEventGuard 注入埋点限频器；nil 表示不可用，事件丢弃。
func (s *AccountService) SetEventGuard(g *quota.Guard) { s.eventGuard = g }

// SetPayReady 注入"支付是否可用"的判断。nil 或不调用表示不检查。
func (s *AccountService) SetPayReady(ready func() bool) {
	s.payReady = ready
}

// NewAccountService 构造服务。
func NewAccountService(repo AccountRepo, guard *ratelimit.Limiter, geo *geoip.Resolver) *AccountService {
	return &AccountService{
		repo: repo, guard: guard, geo: geo, cool: NewContentGuard(guard), now: time.Now,
	}
}

// region 解析 IP 对应的省级地区；没有地区库时返回空串。
//
// 这里不返回 geoip.Unknown：空串的语义是「没解析过」，后台回填脚本据此判断
// 哪些行还要重算；写「未知」就把没解析过的行和真的查不到的行混成一类了。
func (s *AccountService) region(ip string) string {
	if s.geo == nil {
		return ""
	}
	return s.geo.Province(ip)
}

// Login 用口令登录；旧 md5 口令验证通过后自动升级为 PBKDF2。
// Login 用口令登录；旧 md5 口令验证通过后自动升级为 PBKDF2。
//
// 频控必须排在查库与 PBKDF2 之前：口令哈希是 10 万次迭代，
// 不先拒绝就等于白送攻击者一个 CPU 放大器。IP 与用户名双维度——
// 单 IP 换账号、多 IP 撞同一账号，两种爆破都要拦。
func (s *AccountService) Login(ctx context.Context, username, password, ip string) (Session, error) {
	name := strings.TrimSpace(username)
	if name == "" || password == "" {
		return Session{}, ErrBadCredentials
	}
	rules := LoginRules(ip, name)
	if err := s.checkThrottle(ctx, rules); err != nil {
		return Session{}, err
	}
	cred, err := s.repo.Credentials(ctx, name)
	if errors.Is(err, mysql.ErrAccountNotFound) {
		// 账号不存在与口令错误对外一致，失败计数也要一致：
		// 否则"哪个号不存在"会从频控反馈里漏出去，成了用户名枚举。
		s.guard.Fail(ctx, rules...)
		return Session{}, ErrBadCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("service: 查询账号失败: %w", err)
	}
	if cred.Status == account.StatusBanned {
		return Session{}, ErrBanned
	}
	if err := s.verifyAndUpgrade(ctx, cred, password); err != nil {
		s.guard.Fail(ctx, rules...)
		return Session{}, err
	}
	s.guard.Reset(ctx, rules...)

	now := s.now()
	if err := s.repo.TouchLogin(ctx, cred.ID, ip, s.region(ip), now); err != nil {
		return Session{}, fmt.Errorf("service: 更新登录信息失败: %w", err)
	}
	return s.session(ctx, cred, now)
}

// Logout 轮换会话盐，让该账号已下发的 cookie 立刻失效。
//
// 客户端的登录态是盐派生的 user_check，服务端没有会话表可删，
// 换盐是唯一能"一键踢掉全部设备"的手段（改密走的是同一条路）。
func (s *AccountService) Logout(ctx context.Context, accountID int64) error {
	if accountID <= 0 {
		return nil
	}
	if err := s.repo.RotateSessionSalt(ctx, accountID); err != nil {
		return fmt.Errorf("service: 登出失败: %w", err)
	}
	return nil
}

// verifyAndUpgrade 校验口令；旧 md5 通过后就地升级为 PBKDF2。
//
// 单独成函数：登录的复杂度已经压在"取号 → 状态 → 校验 → 记登录 → 取资料"，
// 把算法分流再放进来会超圈复杂度阈值，也不利于单独测升级逻辑。
func (s *AccountService) verifyAndUpgrade(ctx context.Context, cred account.Credentials, password string) error {
	ok, upgrade, err := account.VerifyPassword(password, cred.PasswordHash)
	if err != nil || !ok {
		return ErrBadCredentials
	}
	if !upgrade {
		return nil
	}
	hash, herr := account.HashPassword(password)
	if herr != nil {
		// 升级失败不阻断登录：下次登录再试，避免因写库抖动把人挡在门外
		return nil
	}
	_ = s.repo.UpdatePasswordHash(ctx, cred.ID, hash)
	return nil
}

// session 组装返回给客户端的登录态。
func (s *AccountService) session(ctx context.Context, cred account.Credentials, now time.Time) (Session, error) {
	profile, err := s.repo.Profile(ctx, cred.ID, now)
	if err != nil {
		return Session{}, fmt.Errorf("service: 读取账号资料失败: %w", err)
	}
	return Session{
		AccountID: cred.ID,
		Username:  cred.Username,
		UserCheck: account.UserCheck(cred.SessionSalt, cred.Username, cred.ID),
		Profile:   profile,
	}, nil
}

// SessionByID 按账号 id 直接签发会话（扫码登录确认后由 Web 轮询取用）。
//
// 不校验口令是刻意的：调用方必须先证明"我是这个账号"（App 已登录并确认票据），
// 这里只负责把账号转成与密码登录完全一致的 cookie 值。
func (s *AccountService) SessionByID(ctx context.Context, id int64) (Session, error) {
	if id <= 0 {
		return Session{}, ErrBadCredentials
	}
	cred, err := s.repo.CredentialsByID(ctx, id)
	if errors.Is(err, mysql.ErrAccountNotFound) {
		return Session{}, ErrBadCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("service: 读取账号失败: %w", err)
	}
	if cred.Status == account.StatusBanned {
		return Session{}, ErrBanned
	}
	return s.session(ctx, cred, s.now())
}

// Register 注册并直接下发登录态（与旧客户端行为一致：注册后即是登录）。
//
// `code` 只在手机号注册时使用：先消费 register 验证码，再落库。
// 账号注册（非手机号）不要求验证码，保持老客户端 `code=""` 的调用兼容。
func (s *AccountService) Register(ctx context.Context, username, password, code, ip string) (Session, error) {
	name := strings.TrimSpace(username)
	if err := validateCredentials(name, password); err != nil {
		return Session{}, err
	}
	// 先计数再做 PBKDF2：注册同样要算 10 万次迭代，
	// 额度用完后连哈希都不该算（否则注册接口就是另一个 CPU 放大器）。
	rules := RegisterRules(ip)
	if err := s.checkThrottle(ctx, rules); err != nil {
		return Session{}, err
	}
	modes, _ := s.repo.SettingString(ctx, "register_modes", `["account"]`)
	phoneOn := strings.Contains(modes, `"phone"`)
	accountOn := strings.Contains(modes, `"account"`) || !phoneOn
	isPhone := phonePattern.MatchString(name)
	if !accountOn && !isPhone {
		return Session{}, ErrWeakInput
	}
	if isPhone && phoneOn {
		ok, err := s.repo.VerifySmsCodeGuarded(ctx, name, "register", strings.TrimSpace(code))
		if errors.Is(err, mysql.ErrSmsBlocked) {
			return Session{}, ErrSmsBlocked
		}
		if err != nil {
			return Session{}, fmt.Errorf("service: 校验注册验证码失败: %w", err)
		}
		if !ok {
			return Session{}, ErrBadSmsCode
		}
	}
	s.guard.Count(ctx, rules...)
	return s.createAccount(ctx, name, password, ip)
}

// createAccount 生成口令哈希与会话盐、落库，并按注册结果签发登录态。
//
// 与 Register 分开：上面那段只回答"要不要放行"（校验 + 频控），这一段只回答
// "怎么落库、怎么签发"。两段各自可改，频控的顺序也不会被哈希流程牵动。
func (s *AccountService) createAccount(ctx context.Context, name, password, ip string) (Session, error) {
	hash, err := account.HashPassword(password)
	if err != nil {
		return Session{}, fmt.Errorf("service: 生成口令哈希失败: %w", err)
	}
	salt, err := account.SessionSalt()
	if err != nil {
		return Session{}, fmt.Errorf("service: 生成会话盐失败: %w", err)
	}
	id, err := s.repo.Create(ctx, mysql.CreateAccountInput{
		Username:     name,
		PasswordHash: hash,
		SessionSalt:  salt,
		Nickname:     name,
		IP:           ip,
		Region:       s.region(ip),
	})
	if err != nil {
		// 用户名唯一键冲突：仓库包成 ErrDuplicateUsername，这里只做翻译
		if errors.Is(err, mysql.ErrDuplicateUsername) {
			return Session{}, ErrUsernameTaken
		}
		return Session{}, fmt.Errorf("service: 注册失败: %w", err)
	}
	return s.session(ctx, account.Credentials{
		ID: id, Username: name, SessionSalt: salt,
	}, s.now())
}

// Detail 返回账号资料。
func (s *AccountService) Detail(ctx context.Context, id int64) (account.Account, error) {
	profile, err := s.repo.Profile(ctx, id, s.now())
	if errors.Is(err, mysql.ErrAccountNotFound) {
		return account.Account{}, ErrBadCredentials
	}
	if err != nil {
		return account.Account{}, fmt.Errorf("service: 读取账号资料失败: %w", err)
	}
	return profile, nil
}

// UpdateNickname 更新昵称（只允许这一项，防止客户端批量改字段）。
func (s *AccountService) UpdateNickname(ctx context.Context, id int64, nickname string) error {
	name := strings.TrimSpace(nickname)
	if name == "" || len([]rune(name)) > 32 {
		return ErrWeakInput
	}
	if err := s.repo.UpdateNickname(ctx, id, name); err != nil {
		return fmt.Errorf("service: 更新昵称失败: %w", err)
	}
	return nil
}

// Authenticate 校验客户端 cookie 组合，返回账号 id。
func (s *AccountService) Authenticate(ctx context.Context, id int64, username, userCheck string) (int64, error) {
	if id <= 0 || username == "" || userCheck == "" {
		return 0, ErrBadCredentials
	}
	cred, err := s.repo.CredentialsByID(ctx, id)
	if errors.Is(err, mysql.ErrAccountNotFound) {
		return 0, ErrBadCredentials
	}
	if err != nil {
		return 0, fmt.Errorf("service: 校验登录态失败: %w", err)
	}
	if cred.Username != username || cred.Status == account.StatusBanned {
		return 0, ErrBadCredentials
	}
	if !account.VerifyUserCheck(userCheck, cred.SessionSalt, cred.Username, cred.ID) {
		return 0, ErrBadCredentials
	}
	return cred.ID, nil
}

func validateCredentials(username, password string) error {
	n := len([]rune(username))
	if n < minUsernameLen || n > maxUsernameLen {
		return ErrWeakInput
	}
	if len(password) < minPasswordLen || len(password) > maxPasswordLen {
		return ErrWeakInput
	}
	return nil
}

// Setting 读取字符串配置（SSV 密钥、提示文案等由 handler 取用）。
func (s *AccountService) Setting(ctx context.Context, key, def string) (string, error) {
	return s.repo.SettingString(ctx, key, def)
}
