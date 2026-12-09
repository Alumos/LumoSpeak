// Package sound 实现社区音效板（docs/02 §7）：上传、列表、删除和文件下载。
// 播放由客户端经 LiveKit data（topic=sfx）触发，各自从缓存本地播放，服务器不参与。
package sound

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/httpx"
	"lumospeak/server/internal/ratelimit"
	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/space"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

var idRe = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

type Service struct {
	St       *store.Store
	Auth     *auth.Service
	Space    *space.Service
	Settings *settings.Service
	DataDir  string

	once    sync.Once
	uploads *ratelimit.Limiter // 每人每分钟 10 次上传
}

func (s *Service) dir() string { return filepath.Join(s.DataDir, "media", "sounds") }

func (s *Service) path(id string) string { return filepath.Join(s.dir(), id+".wav") }

func (s *Service) Routes(mux *http.ServeMux) {
	s.once.Do(func() { s.uploads = ratelimit.New(10, time.Minute) })
	mux.Handle("GET /api/spaces/{id}/sounds", auth.Require(http.HandlerFunc(s.handleList)))
	mux.Handle("POST /api/spaces/{id}/sounds", s.Auth.CSRF(auth.Require(http.HandlerFunc(s.handleUpload))))
	mux.Handle("DELETE /api/sounds/{id}", s.Auth.CSRF(auth.Require(http.HandlerFunc(s.handleDelete))))
	// 文件公开：ID 不可猜，访客在房间里也要能播放别人触发的音效
	mux.HandleFunc("GET /api/sounds/{file}", s.handleFile)
}

type soundDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	DurationMs int64  `json:"duration_ms"`
	Mine       bool   `json:"mine"`
}

func notFound(w http.ResponseWriter) {
	httpx.Error(w, http.StatusNotFound, "not_found", "找不到这个社区，刷新一下")
}

// spaceRole 要求当前用户是社区成员，返回是否能管理（社区或站点管理员）。
func (s *Service) spaceRole(r *http.Request, spaceID string) (admin, ok bool) {
	u := auth.CurrentUser(r.Context())
	role, ok := s.Space.SpaceRole(r.Context(), spaceID, u.ID)
	return ok && (role == "admin" || u.Role == "owner" || u.Role == "admin"), ok
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	sid := r.PathValue("id")
	if _, ok := s.spaceRole(r, sid); !ok {
		notFound(w)
		return
	}
	rows, err := s.St.Q.ListSounds(r.Context(), sid)
	if err != nil {
		internal(w, err)
		return
	}
	uid := auth.CurrentUser(r.Context()).ID
	out := make([]soundDTO, len(rows))
	for i, x := range rows {
		out[i] = soundDTO{x.ID, x.Name, x.DurationMs, x.CreatedBy.String == uid}
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Service) handleUpload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	sid := r.PathValue("id")
	u := auth.CurrentUser(ctx)
	if _, ok := s.spaceRole(r, sid); !ok {
		notFound(w)
		return
	}
	if ok, _ := s.uploads.Allow(u.ID); !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "传得太快了，歇一下")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxBytes+8<<10) // 留出 multipart 头的余量
	if err := r.ParseMultipartForm(MaxBytes + 8<<10); err != nil {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "音效文件最大 300 KB")
		return
	}
	defer r.MultipartForm.RemoveAll()
	name := strings.TrimSpace(r.FormValue("name"))
	if n := utf8.RuneCountInString(name); n == 0 || n > 20 {
		httpx.Error(w, http.StatusBadRequest, "bad_name", "名字需要 1–20 个字")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "no_file", "没有收到文件")
		return
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil || len(b) > MaxBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "too_large", "音效文件最大 300 KB")
		return
	}
	ms, err := checkWAV(b)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_audio", err.Error())
		return
	}
	n, err := s.St.Q.CountSounds(ctx, sid)
	if err != nil {
		internal(w, err)
		return
	}
	if limit := s.Settings.Must(ctx).SoundLimit; n >= int64(limit) {
		httpx.Error(w, http.StatusConflict, "too_many", "这个社区的音效已经满了，先删掉一些")
		return
	}
	id := ulid.Make().String()
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		internal(w, err)
		return
	}
	// 先写临时文件再改名，库里的记录只指向完整的文件
	tmp := s.path(id) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		internal(w, err)
		return
	}
	if err := os.Rename(tmp, s.path(id)); err != nil {
		_ = os.Remove(tmp)
		internal(w, err)
		return
	}
	if err := s.St.Q.CreateSound(ctx, db.CreateSoundParams{
		ID: id, SpaceID: sid, Name: name, CreatedBy: sql.NullString{String: u.ID, Valid: true},
		Bytes: int64(len(b)), DurationMs: int64(ms), CreatedAt: time.Now().UnixMilli(),
	}); err != nil {
		_ = os.Remove(s.path(id))
		internal(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, soundDTO{id, name, int64(ms), true})
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	snd, err := s.St.Q.GetSound(ctx, r.PathValue("id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个音效已经删掉了")
		return
	}
	admin, ok := s.spaceRole(r, snd.SpaceID)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "这个音效已经删掉了")
		return
	}
	if !admin && snd.CreatedBy.String != auth.CurrentUser(ctx).ID {
		httpx.Error(w, http.StatusForbidden, "forbidden", "只能删除自己上传的音效")
		return
	}
	if err := s.St.Q.DeleteSound(ctx, snd.ID); err != nil {
		internal(w, err)
		return
	}
	if err := os.Remove(s.path(snd.ID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("remove sound file", "id", snd.ID, "err", err)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleFile(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".wav")
	if !ok || !idRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(s.path(id))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// 文件内容随 ID 固定，可以长期缓存（也可以走 CDN）
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", "audio/wav")
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// Sweep 删除库里没有记录的音效文件（上传中途失败、社区被删除等情况留下的）。
func (s *Service) Sweep(ctx context.Context) (int, error) {
	ids, err := s.St.Q.ListAllSoundIDs(ctx)
	if err != nil {
		return 0, err
	}
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	ents, err := os.ReadDir(s.dir())
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range ents {
		id, _, _ := strings.Cut(e.Name(), ".")
		info, err := e.Info()
		// 刚写下的临时文件可能还在上传中，留一小时再清
		if e.IsDir() || known[id] || err != nil || time.Since(info.ModTime()) < time.Hour {
			continue
		}
		if os.Remove(filepath.Join(s.dir(), e.Name())) == nil {
			n++
		}
	}
	return n, nil
}

// Janitor 每天清理一次孤儿文件。
func (s *Service) Janitor(ctx context.Context) {
	t := time.NewTicker(24 * time.Hour)
	defer t.Stop()
	for {
		if n, err := s.Sweep(ctx); err != nil {
			slog.Warn("sound sweep", "err", err)
		} else if n > 0 {
			slog.Info("sound sweep", "removed", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("internal error", "err", err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "服务器出了点问题，稍后再试")
}
