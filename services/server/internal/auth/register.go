package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/store/db"
)

// Hooks 让 auth 在账号创建后通知其他模块（如建默认社区、加入社区），避免包之间循环依赖。
type Hooks struct {
	OwnerCreated func(ctx context.Context, userID string) error
	UserJoined   func(ctx context.Context, userID string) error
}

// RegistrationMode 返回 invite（默认）| open | closed。
func (s *Service) RegistrationMode(ctx context.Context) string {
	v, err := s.St.Q.GetSetting(ctx, "registration_mode")
	if err != nil || (v != "open" && v != "closed") {
		return "invite"
	}
	return v
}

// Problem 是可以直接返回给前端的业务错误。
type Problem struct {
	Status  int
	Code    string
	Message string
}

func (p *Problem) Write(w http.ResponseWriter) { httpx.Error(w, p.Status, p.Code, p.Message) }

// Account 是创建成员账号的输入。
type Account struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
	Invite      string `json:"invite"`
}

// CreateAccount 按站点注册模式创建成员账号：邀请码在同一事务里原子扣减，成功后触发 UserJoined。
func (s *Service) CreateAccount(ctx context.Context, in Account) (string, *Problem, error) {
	mode := s.RegistrationMode(ctx)
	if mode == "closed" {
		return "", &Problem{http.StatusForbidden, "registration_closed", "站点暂时不开放注册，找站长要账号吧"}, nil
	}
	acc := setupReq{Username: in.Username, DisplayName: in.DisplayName, Password: in.Password}
	if code, msg := validateAccount(&acc); code != "" {
		return "", &Problem{http.StatusBadRequest, code, msg}, nil
	}
	invite := NormalizeCode(in.Invite)
	if mode == "invite" && invite == "" {
		return "", &Problem{http.StatusBadRequest, "invite_required", "需要邀请码，找站长或朋友要一个"}, nil
	}

	now := s.now().UnixMilli()
	uid := ulid.Make().String()
	tx, err := s.St.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	q := s.St.Q.WithTx(tx)
	if invite != "" {
		n, err := q.UseInvite(ctx, db.UseInviteParams{Code: invite, ExpiresAt: sql.NullInt64{Int64: now, Valid: true}})
		if err != nil {
			return "", nil, err
		}
		if n != 1 {
			return "", &Problem{http.StatusBadRequest, "bad_invite", "邀请码无效、过期或已经用完了"}, nil
		}
	}
	if err := q.CreateUser(ctx, db.CreateUserParams{
		ID: uid, Username: acc.Username, DisplayName: acc.DisplayName,
		PwHash: HashPassword(acc.Password), SiteRole: "member", CreatedAt: now,
	}); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return "", &Problem{http.StatusConflict, "username_taken", "这个用户名被占用了，换一个"}, nil
		}
		return "", nil, err
	}
	if invite != "" {
		if err := q.RecordInviteUse(ctx, db.RecordInviteUseParams{Code: invite, UserID: uid, UsedAt: now}); err != nil {
			return "", nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", nil, err
	}
	if s.Hooks.UserJoined != nil {
		if err := s.Hooks.UserJoined(ctx, uid); err != nil {
			return "", nil, err
		}
	}
	return uid, nil, nil
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req Account
	if !httpx.Decode(w, r, &req) {
		return
	}
	if !s.AllowRegister(r) {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "注册太频繁了，过一会儿再试")
		return
	}
	uid, prob, err := s.CreateAccount(r.Context(), req)
	if err != nil {
		internal(w, err)
		return
	}
	if prob != nil {
		prob.Write(w)
		return
	}
	if err := s.StartSession(w, r, uid); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AllowRegister 按 IP 限制注册频率（docs/04 §6：每小时 5 次）。
func (s *Service) AllowRegister(r *http.Request) bool {
	s.regOnce.Do(func() { s.regByIP = ratelimit.New(5, time.Hour) })
	ok, _ := s.regByIP.Allow(s.IP.Get(r))
	return ok
}

// 邀请码和房间口令的字符集，排除易混字符 0 O 1 I L。
const codeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// RandomCode 生成 n 位口令。
func RandomCode(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b)
}

// NormalizeCode 去掉空格和横线并转为大写，输入时不区分大小写。
func NormalizeCode(s string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
}

// RequireAdmin 只允许站长和站点管理员。
func RequireAdmin(next http.Handler) http.Handler { return requireAdmin(next) }

func requireAdmin(next http.Handler) http.Handler {
	return Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u := CurrentUser(r.Context()); u.Role != "owner" && u.Role != "admin" {
			httpx.Error(w, http.StatusForbidden, "forbidden", "只有站长和管理员可以这样做")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

type inviteDTO struct {
	Code      string `json:"code"`
	MaxUses   *int64 `json:"max_uses"`
	UsedCount int64  `json:"used_count"`
	ExpiresAt *int64 `json:"expires_at"`
	Revoked   bool   `json:"revoked"`
	CreatedAt int64  `json:"created_at"`
	CreatedBy string `json:"created_by"`
}

func nullable(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	return &v.Int64
}

func (s *Service) handleListInvites(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListInvites(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]inviteDTO, 0, len(rows))
	for _, x := range rows {
		out = append(out, inviteDTO{Code: x.Code, MaxUses: nullable(x.MaxUses), UsedCount: x.UsedCount,
			ExpiresAt: nullable(x.ExpiresAt), Revoked: x.RevokedAt.Valid, CreatedAt: x.CreatedAt, CreatedBy: x.CreatedByName})
	}
	httpx.JSON(w, http.StatusOK, out)
}

type createInviteReq struct {
	MaxUses      int64 `json:"max_uses"`      // 0 = 不限
	ExpiresHours int64 `json:"expires_hours"` // 0 = 不过期
}

func (s *Service) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req createInviteReq
	if !httpx.Decode(w, r, &req) {
		return
	}
	if req.MaxUses < 0 || req.MaxUses > 1000 || req.ExpiresHours < 0 || req.ExpiresHours > 24*365 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "使用次数 0–1000，有效期 0–8760 小时")
		return
	}
	now := s.now()
	p := db.CreateInviteParams{Code: RandomCode(8), CreatedBy: CurrentUser(r.Context()).ID, CreatedAt: now.UnixMilli()}
	if req.MaxUses > 0 {
		p.MaxUses = sql.NullInt64{Int64: req.MaxUses, Valid: true}
	}
	if req.ExpiresHours > 0 {
		p.ExpiresAt = sql.NullInt64{Int64: now.Add(time.Duration(req.ExpiresHours) * time.Hour).UnixMilli(), Valid: true}
	}
	if err := s.St.Q.CreateInvite(r.Context(), p); err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, inviteDTO{Code: p.Code, MaxUses: nullable(p.MaxUses), ExpiresAt: nullable(p.ExpiresAt), CreatedAt: p.CreatedAt})
}

func (s *Service) handleRevokeInvite(w http.ResponseWriter, r *http.Request) {
	n, err := s.St.Q.RevokeInvite(r.Context(), db.RevokeInviteParams{
		RevokedAt: sql.NullInt64{Int64: s.now().UnixMilli(), Valid: true}, Code: NormalizeCode(r.PathValue("code")),
	})
	if err != nil {
		internal(w, err)
		return
	}
	if n == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "邀请码不存在或已经作废")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
