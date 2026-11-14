package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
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

// 账号规则：与旧客户端注册表单的下限保持一致。
const (
	minUsernameLen = 3
	maxUsernameLen = 32
	minPasswordLen = 6
	maxPasswordLen = 64
)

// AccountRepo 是账号域仓库契约。
type AccountRepo interface {
	Credentials(ctx context.Context, username string) (account.Credentials, error)
	CredentialsByID(ctx context.Context, id int64) (account.Credentials, error)
	Profile(ctx context.Context, id int64, now time.Time) (account.Account, error)
	Create(ctx context.Context, in mysql.CreateAccountInput) (int64, error)
	UpdatePasswordHash(ctx context.Context, id int64, hash string) error
	TouchLogin(ctx context.Context, id int64, ip string, at time.Time) error
	UpdateNickname(ctx context.Context, id int64, nickname string) error

	AddFavorite(ctx context.Context, accountID int64, vodID int) error
	RemoveFavorites(ctx context.Context, accountID int64, vodIDs []int) error
	ListFavorites(ctx context.Context, accountID int64, page, limit int) ([]mysql.FavoriteItem, int, error)

	SaveProgress(ctx context.Context, accountID int64, p mysql.Progress) error
	GetProgress(ctx context.Context, accountID int64, vodID int) (mysql.Progress, error)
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
	UpgradeGroup(ctx context.Context, accountID int64, groupID, months int, cost float64, now time.Time) error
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
	EpisodeURL(ctx context.Context, vodID, sourceIndex, episodeNo int) (string, error)
	IsUnlocked(ctx context.Context, accountID int64, vodID, episodeNo int) (bool, error)
	AddUnlock(ctx context.Context, accountID int64, vodID, episodeNo int, source string) error
	UnlockWithPoints(ctx context.Context, accountID int64, vodID, episodeNo, cost int) (bool, float64, error)
	SsvSeen(ctx context.Context, transID string) (bool, error)
	RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error

	CreateOrder(ctx context.Context, o mysql.OrderRow) (int64, error)
	ListOrders(ctx context.Context, accountID int64, page, limit int) ([]mysql.OrderRow, int, error)
	OrderByNo(ctx context.Context, orderNo string, accountID int64) (mysql.OrderRow, error)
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
	now  func() time.Time
}

// NewAccountService 构造服务。
func NewAccountService(repo AccountRepo) *AccountService {
	return &AccountService{repo: repo, now: time.Now}
}

// Login 用口令登录；旧 md5 口令验证通过后自动升级为 PBKDF2。
func (s *AccountService) Login(ctx context.Context, username, password, ip string) (Session, error) {
	name := strings.TrimSpace(username)
	if name == "" || password == "" {
		return Session{}, ErrBadCredentials
	}
	cred, err := s.repo.Credentials(ctx, name)
	if errors.Is(err, mysql.ErrAccountNotFound) {
		return Session{}, ErrBadCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("service: 查询账号失败: %w", err)
	}
	if cred.Status == account.StatusBanned {
		return Session{}, ErrBanned
	}
	if err := s.verifyAndUpgrade(ctx, cred, password); err != nil {
		return Session{}, err
	}

	now := s.now()
	if err := s.repo.TouchLogin(ctx, cred.ID, ip, now); err != nil {
		return Session{}, fmt.Errorf("service: 更新登录信息失败: %w", err)
	}
	return s.session(ctx, cred, now)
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

// Register 注册并直接下发登录态（与旧客户端行为一致：注册后即是登录）。
func (s *AccountService) Register(ctx context.Context, username, password, ip string) (Session, error) {
	name := strings.TrimSpace(username)
	if err := validateCredentials(name, password); err != nil {
		return Session{}, err
	}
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
	})
	if err != nil {
		// 唯一键冲突（1062）说明用户名被占用；其它错误原样上抛
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return Session{}, ErrUsernameTaken
		}
		return Session{}, fmt.Errorf("service: 注册失败: %w", err)
	}

	now := s.now()
	profile, err := s.repo.Profile(ctx, id, now)
	if err != nil {
		return Session{}, fmt.Errorf("service: 读取账号资料失败: %w", err)
	}
	return Session{
		AccountID: id,
		Username:  name,
		UserCheck: account.UserCheck(salt, name, id),
		Profile:   profile,
	}, nil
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
