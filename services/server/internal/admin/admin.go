// Package admin 实现管理后台的站点设置和"存储"页（docs/02 §9、§10），以及数据清理、备份任务。
package admin

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/lk"
	"lumospeak/server/internal/media"
	"lumospeak/server/internal/presence"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

const (
	backupDir     = "backups"
	backupPrefix  = "lumo-"
	backupSuffix  = ".db"
	auditKeep     = 365 * 24 * time.Hour
	cleanupEvery  = time.Hour
	dailyEvery    = 24 * time.Hour
	diskLowFactor = 0.10
)

type Service struct {
	St       *store.Store
	Auth     *auth.Service
	Settings *settings.Service
	DataDir  string
	DBPath   string
	Now      func() time.Time
	Presence *presence.Presence // 用户当前所在语音、访客在线数
	Rooms    *lk.RoomService
	Space    *space.Service

	statsMu sync.Mutex
	stats   map[string]rtcStats // LiveKit 身份 -> 最近一次上报

	once sync.Once
	key  []byte     // 确认令牌的 HMAC 密钥，进程内随机
	mu   sync.Mutex // 清理和备份不并发执行
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) init() {
	s.once.Do(func() {
		s.key = make([]byte, 32)
		_, _ = rand.Read(s.key)
	})
}

func (s *Service) Routes(mux *http.ServeMux) {
	s.init()
	read := func(h http.HandlerFunc) http.Handler { return auth.RequireAdmin(h) }
	write := func(h http.HandlerFunc) http.Handler { return s.Auth.CSRF(auth.RequireAdmin(h)) }
	mux.Handle("GET /api/admin/settings", read(s.handleGet))
	mux.Handle("PATCH /api/admin/settings", write(s.handleSave))
	mux.Handle("GET /api/admin/settings/audit", read(s.handleAudit))
	mux.Handle("POST /api/admin/storage/preview", write(s.handlePreview))
	mux.Handle("GET /api/admin/storage", read(s.handleStorage))
	mux.Handle("POST /api/admin/storage/cleanup", write(s.handleCleanup))
	mux.Handle("GET /api/admin/notices", read(s.handleNotices))
	s.peopleRoutes(mux)
	s.voiceRoutes(mux)
}

// ---- 设置 ----

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	v, err := s.Settings.Get(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, v)
}

// Preview 是按新设置清理时预计删除的数据量。
type Preview struct {
	Messages     int64  `json:"messages"`
	MessageBytes int64  `json:"message_bytes"`
	Sessions     int64  `json:"sessions"`
	Backups      int64  `json:"backups"`
	BackupBytes  int64  `json:"backup_bytes"`
	Images       int64  `json:"images"`
	ImageBytes   int64  `json:"image_bytes"`
	ConfirmToken string `json:"confirm_token,omitempty"`
}

func (p Preview) destructive() bool { return p.Messages+p.Sessions+p.Backups+p.Images > 0 }

func (s *Service) preview(ctx context.Context, v settings.Values) (Preview, error) {
	var p Preview
	now := s.now()
	if v.MessageRetentionDays > 0 {
		row, err := s.St.Q.CountMessagesBefore(ctx, now.AddDate(0, 0, -v.MessageRetentionDays).UnixMilli())
		if err != nil {
			return p, err
		}
		p.Messages, p.MessageBytes = row.N, row.Bytes
	}
	n, err := s.St.Q.CountSessionsIdleSince(ctx, db.CountSessionsIdleSinceParams{
		LastSeenAt: now.AddDate(0, 0, -v.SessionTTLDays).UnixMilli(), ExpiresAt: now.UnixMilli()})
	if err != nil {
		return p, err
	}
	p.Sessions = n
	if p.Images, p.ImageBytes, err = media.Preview(ctx, s.St, v, now); err != nil {
		return p, err
	}
	if v.BackupKeep > 0 {
		for _, b := range s.backups()[min(v.BackupKeep, len(s.backups())):] {
			p.Backups++
			p.BackupBytes += b.size
		}
	}
	if p.destructive() {
		p.ConfirmToken = s.token(v)
	}
	return p, nil
}

// token 绑定到具体的新设置：设置变了，旧令牌就不能用。
func (s *Service) token(v settings.Values) string {
	b, _ := json.Marshal(v)
	m := hmac.New(sha256.New, s.key)
	m.Write(b)
	return hex.EncodeToString(m.Sum(nil))[:32]
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Settings settings.Values `json:"settings"`
	}
	req.Settings = s.Settings.Must(r.Context())
	if !httpx.Decode(w, r, &req) {
		return
	}
	if e := req.Settings.Validate(); e != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_setting", e.Key+" "+e.Message)
		return
	}
	p, err := s.preview(r.Context(), req.Settings)
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (s *Service) handleSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		Settings     settings.Values `json:"settings"`
		ConfirmToken string          `json:"confirm_token"`
	}
	req.Settings = s.Settings.Must(ctx) // 没传的字段保持不变
	if !httpx.Decode(w, r, &req) {
		return
	}
	if e := req.Settings.Validate(); e != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_setting", e.Key+" "+e.Message)
		return
	}
	p, err := s.preview(ctx, req.Settings)
	if err != nil {
		internal(w, err)
		return
	}
	if p.destructive() && !hmac.Equal([]byte(req.ConfirmToken), []byte(p.ConfirmToken)) {
		httpx.Error(w, http.StatusConflict, "confirm_required", "这次修改会删除数据，请先预览并确认")
		return
	}
	changes, err := s.Settings.Save(ctx, req.Settings, auth.CurrentUser(ctx).ID)
	if err != nil {
		internal(w, err)
		return
	}
	for _, c := range changes {
		slog.Info("setting changed", "key", c.Key, "old", c.Old, "new", c.New)
	}
	res, err := s.Cleanup(context.WithoutCancel(ctx))
	if err != nil {
		slog.Warn("cleanup after save", "err", err)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"settings": req.Settings, "changes": changes, "cleaned": res})
}

type auditDTO struct {
	ID        string `json:"id"`
	Key       string `json:"key"`
	Old       string `json:"old"`
	New       string `json:"new"`
	By        string `json:"by"`
	ChangedAt int64  `json:"changed_at"`
}

func (s *Service) handleAudit(w http.ResponseWriter, r *http.Request) {
	rows, err := s.St.Q.ListSettingAudit(r.Context(), 100)
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]auditDTO, len(rows))
	for i, x := range rows {
		out[i] = auditDTO{x.ID, x.Key, x.OldValue, x.NewValue, x.ChangedByName, x.ChangedAt}
	}
	httpx.JSON(w, http.StatusOK, out)
}

// ---- 存储 ----

type backupFile struct {
	path string
	size int64
	mod  time.Time
}

// backups 列出备份文件，最新的在前。
func (s *Service) backups() []backupFile {
	dir := filepath.Join(s.DataDir, backupDir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []backupFile
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasPrefix(n, backupPrefix) || !strings.HasSuffix(n, backupSuffix) {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, backupFile{filepath.Join(dir, n), info.Size(), info.ModTime()})
		}
	}
	// 文件名里是 UTC 时间，按名字倒序即从新到旧
	slices.SortFunc(out, func(a, b backupFile) int { return strings.Compare(b.path, a.path) })
	return out
}

func dirSize(root string) int64 {
	var n int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func fileSize(p string) int64 {
	if info, err := os.Stat(p); err == nil {
		return info.Size()
	}
	return 0
}

type usage struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes,omitempty"`
}

func (s *Service) handleStorage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, err := s.St.Q.StorageCounts(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	v, _ := s.Settings.Get(ctx)
	bs := s.backups()
	var bbytes, latest int64
	for _, b := range bs {
		bbytes += b.size
	}
	if len(bs) > 0 {
		latest = bs[0].mod.UnixMilli()
	}
	free, total := diskSpace(s.DataDir)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"settings": v,
		"usage": map[string]any{
			"messages":   usage{c.Messages, c.MessageBytes},
			"sessions":   usage{Count: c.Sessions},
			"guests":     usage{Count: c.Guests},
			"join_codes": usage{Count: c.JoinCodes},
			"invites":    usage{Count: c.Invites},
			"users":      usage{Count: c.Users},
			"sounds":     usage{c.Sounds, c.SoundBytes},
			"images":     usage{c.Images, c.ImageBytes},
			"backups":    map[string]int64{"count": int64(len(bs)), "bytes": bbytes, "latest": latest},
		},
		"db_bytes":   fileSize(s.DBPath) + fileSize(s.DBPath+"-wal") + fileSize(s.DBPath+"-shm"),
		"data_bytes": dirSize(s.DataDir),
		"disk_free":  free,
		"disk_total": total,
	})
}

func (s *Service) handleCleanup(w http.ResponseWriter, r *http.Request) {
	res, err := s.Cleanup(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (s *Service) handleNotices(w http.ResponseWriter, r *http.Request) {
	free, total := diskSpace(s.DataDir)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"disk_low": total > 0 && float64(free) < float64(total)*diskLowFactor,
	})
}

// ---- 清理与备份 ----

// Cleaned 是一次清理删除的数量。
type Cleaned struct {
	Messages int64 `json:"messages"`
	Sessions int64 `json:"sessions"`
	Invites  int64 `json:"invites"`
	Backups  int64 `json:"backups"`
	Images   int64 `json:"images"`
}

// Cleanup 按当前设置删除过期数据。保存设置后立即调用一次，之后每小时一次。
func (s *Service) Cleanup(ctx context.Context) (Cleaned, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var c Cleaned
	v, err := s.Settings.Get(ctx)
	if err != nil {
		return c, err
	}
	now := s.now()
	if v.MessageRetentionDays > 0 {
		if c.Messages, err = s.St.Q.DeleteMessagesBefore(ctx, now.AddDate(0, 0, -v.MessageRetentionDays).UnixMilli()); err != nil {
			return c, err
		}
	}
	if c.Sessions, err = s.St.Q.DeleteSessionsIdleSince(ctx, db.DeleteSessionsIdleSinceParams{
		LastSeenAt: now.AddDate(0, 0, -v.SessionTTLDays).UnixMilli(), ExpiresAt: now.UnixMilli()}); err != nil {
		return c, err
	}
	if c.Invites, err = s.St.Q.DeleteDeadInvites(ctx, sql.NullInt64{Int64: now.UnixMilli(), Valid: true}); err != nil {
		return c, err
	}
	if err := s.St.Q.DeleteOldAudit(ctx, now.Add(-auditKeep).UnixMilli()); err != nil {
		return c, err
	}
	if err := s.St.Q.DeleteOldAdminLog(ctx, now.Add(-auditKeep).UnixMilli()); err != nil {
		return c, err
	}
	if c.Images, err = media.Prune(ctx, s.St, s.DataDir, v, now); err != nil {
		return c, err
	}
	if _, err := media.Sweep(ctx, s.St, s.DataDir, now); err != nil {
		slog.Warn("media sweep", "err", err)
	}
	if v.BackupKeep > 0 { // 0 表示关闭备份；已有的旧备份留给站长自己处理
		for _, b := range s.backups()[min(v.BackupKeep, len(s.backups())):] {
			if err := os.Remove(b.path); err == nil {
				c.Backups++
			}
		}
	}
	if c != (Cleaned{}) {
		slog.Info("cleanup", "messages", c.Messages, "sessions", c.Sessions, "invites", c.Invites, "backups", c.Backups, "images", c.Images)
	}
	return c, nil
}

// Backup 用 VACUUM INTO 做一份在线备份：先写临时文件，完成后再改名，避免留下半个备份。
func (s *Service) Backup(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.DataDir, backupDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	name := backupPrefix + s.now().UTC().Format("20060102T150405Z") + backupSuffix
	final := filepath.Join(dir, name)
	tmp := final + ".tmp"
	_ = os.Remove(tmp)
	if _, err := s.St.DB.ExecContext(ctx, "VACUUM INTO ?", tmp); err != nil {
		_ = os.Remove(tmp)
		return "", fmt.Errorf("vacuum into: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}
	return final, nil
}

// Daily 每天一次：回收删除数据后留下的空页，并在需要时备份。
func (s *Service) Daily(ctx context.Context) {
	if _, err := s.St.DB.ExecContext(ctx, "PRAGMA incremental_vacuum"); err != nil {
		slog.Warn("incremental vacuum", "err", err)
	}
	v := s.Settings.Must(ctx)
	if v.BackupKeep == 0 {
		return
	}
	if bs := s.backups(); len(bs) > 0 && s.now().Sub(bs[0].mod) < dailyEvery-time.Hour {
		return // 最近一天内已经备份过（比如进程刚重启）
	}
	p, err := s.Backup(ctx)
	if err != nil {
		slog.Error("backup", "err", err)
		return
	}
	slog.Info("backup written", "file", filepath.Base(p))
	if _, err := s.Cleanup(ctx); err != nil { // 顺便轮转旧备份
		slog.Warn("cleanup after backup", "err", err)
	}
}

// Janitor 启动时清理一次并检查备份，之后每小时清理、每天做一次 Daily。
func (s *Service) Janitor(ctx context.Context) {
	run := func() {
		if _, err := s.Cleanup(ctx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Warn("cleanup", "err", err)
		}
	}
	run()
	s.Daily(ctx)
	hourly := time.NewTicker(cleanupEvery)
	daily := time.NewTicker(dailyEvery)
	defer hourly.Stop()
	defer daily.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-hourly.C:
			run()
		case <-daily.C:
			s.Daily(ctx)
		}
	}
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}
