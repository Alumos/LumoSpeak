// Package settings 读写站点设置（settings 表），带默认值、范围校验和修改记录。
package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Perms struct {
	Speak bool `json:"speak"`
	Chat  bool `json:"chat"`
	Music bool `json:"music"` // 点歌（还要 bot_control = members）
}

// Values 是全部可在管理后台修改的设置。JSON 字段名即 settings 表的 key。
type Values struct {
	RegistrationMode     string `json:"registration_mode"`      // invite | open | closed
	GuestPerms           Perms  `json:"guest_default_perms"`    // 新口令的访客权限
	MessageRetentionDays int    `json:"message_retention_days"` // 0 = 永久
	TempRoomIdleMinutes  int    `json:"temp_room_idle_minutes"`
	SessionTTLDays       int    `json:"session_ttl_days"`
	BackupKeep           int    `json:"backup_keep"`          // 0 = 不备份
	SoundLimit           int    `json:"sound_limit"`          // 每个社区最多几个音效；调小不删已有的，只是不能再传
	BotControl           string `json:"bot_control"`          // members | admins：谁能点歌和控制播放
	ImageRetentionDays   int    `json:"image_retention_days"` // 聊天图片保留天数，0 = 永久
	MediaQuotaMB         int    `json:"media_quota_mb"`       // 聊天图片总量上限，超出时先删最旧的
	ImageMaxKB           int    `json:"image_max_kb"`         // 单张图片上限
	ICP                  string `json:"icp"`                  // 备案号，登录页底部显示；空 = 不显示
	TempChannelHours     int    `json:"temp_channel_hours"`   // 用户建的临时频道多久后删除
	Wallpaper            bool   `json:"wallpaper"`            // 房间背景图总开关
	WallpaperURL         string `json:"wallpaper_url"`        // 背景图接口，只收 https；空 = 默认接口
	GlassBlur            int    `json:"glass_blur"`           // 毛玻璃模糊半径 px，用户没调时用它
	GlassOpacity         int    `json:"glass_opacity"`        // 玻璃面板不透明度 %
}

func Defaults() Values {
	return Values{
		RegistrationMode:     "invite",
		GuestPerms:           Perms{Speak: true, Chat: true},
		MessageRetentionDays: 180,
		TempRoomIdleMinutes:  30,
		SessionTTLDays:       30,
		BackupKeep:           7,
		SoundLimit:           60,
		BotControl:           "members",
		ImageRetentionDays:   30,
		MediaQuotaMB:         1024,
		ImageMaxKB:           300,
		TempChannelHours:     24,
		Wallpaper:            true,
		GlassBlur:            12,
		GlassOpacity:         60,
	}
}

// Invalid 是设置值超出允许范围。
type Invalid struct{ Key, Message string }

func (e *Invalid) Error() string { return e.Key + ": " + e.Message }

func (v Values) Validate() *Invalid {
	inRange := func(key string, n, lo, hi int) *Invalid {
		if n < lo || n > hi {
			return &Invalid{key, fmt.Sprintf("范围是 %d–%d", lo, hi)}
		}
		return nil
	}
	switch v.RegistrationMode {
	case "invite", "open", "closed":
	default:
		return &Invalid{"registration_mode", "只能是 invite、open 或 closed"}
	}
	if v.BotControl != "members" && v.BotControl != "admins" {
		return &Invalid{"bot_control", "只能是 members 或 admins"}
	}
	if v.MessageRetentionDays != 0 {
		if e := inRange("message_retention_days", v.MessageRetentionDays, 7, 3650); e != nil {
			e.Message = "范围是 7–3650 天，0 表示永久"
			return e
		}
	}
	if e := inRange("temp_room_idle_minutes", v.TempRoomIdleMinutes, 5, 24*60); e != nil {
		return e
	}
	if e := inRange("session_ttl_days", v.SessionTTLDays, 1, 365); e != nil {
		return e
	}
	if e := inRange("backup_keep", v.BackupKeep, 0, 60); e != nil {
		return e
	}
	if e := inRange("sound_limit", v.SoundLimit, 10, 500); e != nil {
		return e
	}
	if v.ImageRetentionDays != 0 {
		if e := inRange("image_retention_days", v.ImageRetentionDays, 1, 365); e != nil {
			return e
		}
	}
	if e := inRange("media_quota_mb", v.MediaQuotaMB, 100, 51200); e != nil {
		return e
	}
	if e := inRange("image_max_kb", v.ImageMaxKB, 100, 2048); e != nil {
		return e
	}
	if e := inRange("temp_channel_hours", v.TempChannelHours, 1, 720); e != nil {
		return e
	}
	if e := inRange("glass_blur", v.GlassBlur, 0, 40); e != nil {
		return e
	}
	if e := inRange("glass_opacity", v.GlassOpacity, 10, 100); e != nil {
		return e
	}
	if !validWallpaperURL(v.WallpaperURL) {
		return &Invalid{"wallpaper_url", "要以 https:// 开头的完整地址，最多 512 个字符"}
	}
	if !validICP(v.ICP) {
		return &Invalid{"icp", "最多 64 个字，不能换行，首尾不能有空格"}
	}
	return nil
}

func validICP(s string) bool {
	if utf8.RuneCountInString(s) > 64 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func validWallpaperURL(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > 512 || strings.TrimSpace(s) != s {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return false
		}
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.Fragment == ""
}

// kv 把设置编码成 settings 表的字符串值。
func (v Values) kv() map[string]string {
	perms, _ := json.Marshal(v.GuestPerms)
	return map[string]string{
		"registration_mode":      v.RegistrationMode,
		"guest_default_perms":    string(perms),
		"message_retention_days": strconv.Itoa(v.MessageRetentionDays),
		"temp_room_idle_minutes": strconv.Itoa(v.TempRoomIdleMinutes),
		"session_ttl_days":       strconv.Itoa(v.SessionTTLDays),
		"backup_keep":            strconv.Itoa(v.BackupKeep),
		"sound_limit":            strconv.Itoa(v.SoundLimit),
		"image_retention_days":   strconv.Itoa(v.ImageRetentionDays),
		"media_quota_mb":         strconv.Itoa(v.MediaQuotaMB),
		"image_max_kb":           strconv.Itoa(v.ImageMaxKB),
		"bot_control":            v.BotControl,
		"icp":                    v.ICP,
		"temp_channel_hours":     strconv.Itoa(v.TempChannelHours),
		"wallpaper":              strconv.FormatBool(v.Wallpaper),
		"wallpaper_url":          v.WallpaperURL,
		"glass_blur":             strconv.Itoa(v.GlassBlur),
		"glass_opacity":          strconv.Itoa(v.GlassOpacity),
	}
}

// parse 读取表中的值；缺失或无法解析的项用默认值，整体不合法时退回默认。
func parse(m map[string]string) Values {
	v := Defaults()
	if s, ok := m["registration_mode"]; ok {
		v.RegistrationMode = s
	}
	if s, ok := m["bot_control"]; ok {
		v.BotControl = s
	}
	if s, ok := m["icp"]; ok && validICP(s) {
		v.ICP = s
	}
	if s, ok := m["wallpaper_url"]; ok && validWallpaperURL(s) {
		v.WallpaperURL = s
	}
	if b, err := strconv.ParseBool(m["wallpaper"]); err == nil {
		v.Wallpaper = b
	}
	if s, ok := m["guest_default_perms"]; ok {
		_ = json.Unmarshal([]byte(s), &v.GuestPerms)
	}
	for key, dst := range map[string]*int{
		"message_retention_days": &v.MessageRetentionDays,
		"temp_room_idle_minutes": &v.TempRoomIdleMinutes,
		"session_ttl_days":       &v.SessionTTLDays,
		"backup_keep":            &v.BackupKeep,
		"sound_limit":            &v.SoundLimit,
		"image_retention_days":   &v.ImageRetentionDays,
		"media_quota_mb":         &v.MediaQuotaMB,
		"image_max_kb":           &v.ImageMaxKB,
		"temp_channel_hours":     &v.TempChannelHours,
		"glass_blur":             &v.GlassBlur,
		"glass_opacity":          &v.GlassOpacity,
	} {
		if n, err := strconv.Atoi(m[key]); err == nil {
			*dst = n
		}
	}
	d := Defaults()
	if v.Validate() != nil { // 逐项回退，坏掉的一项不影响其他项
		if v.RegistrationMode != "invite" && v.RegistrationMode != "open" && v.RegistrationMode != "closed" {
			v.RegistrationMode = d.RegistrationMode
		}
		if v.BotControl != "members" && v.BotControl != "admins" {
			v.BotControl = d.BotControl
		}
		for _, fix := range []struct {
			n      *int
			ok     bool
			defval int
		}{
			{&v.MessageRetentionDays, v.MessageRetentionDays == 0 || (v.MessageRetentionDays >= 7 && v.MessageRetentionDays <= 3650), d.MessageRetentionDays},
			{&v.TempRoomIdleMinutes, v.TempRoomIdleMinutes >= 5 && v.TempRoomIdleMinutes <= 1440, d.TempRoomIdleMinutes},
			{&v.SessionTTLDays, v.SessionTTLDays >= 1 && v.SessionTTLDays <= 365, d.SessionTTLDays},
			{&v.BackupKeep, v.BackupKeep >= 0 && v.BackupKeep <= 60, d.BackupKeep},
			{&v.SoundLimit, v.SoundLimit >= 10 && v.SoundLimit <= 500, d.SoundLimit},
			{&v.ImageRetentionDays, v.ImageRetentionDays >= 0 && v.ImageRetentionDays <= 365, d.ImageRetentionDays},
			{&v.MediaQuotaMB, v.MediaQuotaMB >= 100 && v.MediaQuotaMB <= 51200, d.MediaQuotaMB},
			{&v.ImageMaxKB, v.ImageMaxKB >= 100 && v.ImageMaxKB <= 2048, d.ImageMaxKB},
			{&v.TempChannelHours, v.TempChannelHours >= 1 && v.TempChannelHours <= 720, d.TempChannelHours},
			{&v.GlassBlur, v.GlassBlur >= 0 && v.GlassBlur <= 40, d.GlassBlur},
			{&v.GlassOpacity, v.GlassOpacity >= 10 && v.GlassOpacity <= 100, d.GlassOpacity},
		} {
			if !fix.ok {
				*fix.n = fix.defval
			}
		}
	}
	return v
}

// Change 是一项设置的修改。
type Change struct {
	Key string `json:"key"`
	Old string `json:"old"`
	New string `json:"new"`
}

// Diff 列出从 a 改到 b 变化的项。
func Diff(a, b Values) []Change {
	ka, kb := a.kv(), b.kv()
	var out []Change
	for _, k := range keys {
		if ka[k] != kb[k] {
			out = append(out, Change{k, ka[k], kb[k]})
		}
	}
	return out
}

var keys = []string{"registration_mode", "guest_default_perms",
	"message_retention_days", "temp_room_idle_minutes", "session_ttl_days", "backup_keep", "sound_limit", "bot_control",
	"image_retention_days", "media_quota_mb", "image_max_kb", "icp", "temp_channel_hours",
	"wallpaper", "wallpaper_url", "glass_blur", "glass_opacity"}

type Service struct {
	St *store.Store

	mu    sync.Mutex
	cache *Values
	at    time.Time
}

const cacheFor = time.Minute

// Get 返回当前设置（缓存一分钟；本进程内保存后立即失效）。
func (s *Service) Get(ctx context.Context) (Values, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cache != nil && time.Since(s.at) < cacheFor {
		return *s.cache, nil
	}
	rows, err := s.St.Q.ListSettings(ctx)
	if err != nil {
		return Defaults(), err
	}
	m := make(map[string]string, len(rows))
	for _, r := range rows {
		m[r.Key] = r.Value
	}
	v := parse(m)
	s.cache, s.at = &v, time.Now()
	return v, nil
}

// Must 和 Get 一样，但出错时返回默认值，用在不便处理错误的地方。
func (s *Service) Must(ctx context.Context) Values {
	v, _ := s.Get(ctx)
	return v
}

// Save 保存设置并为每一项变化写修改记录，返回变化列表。
func (s *Service) Save(ctx context.Context, next Values, by string) ([]Change, error) {
	if e := next.Validate(); e != nil {
		return nil, e
	}
	cur, err := s.Get(ctx)
	if err != nil {
		return nil, err
	}
	changes := Diff(cur, next)
	if len(changes) == 0 {
		return nil, nil
	}
	tx, err := s.St.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	q := s.St.Q.WithTx(tx)
	now := time.Now().UnixMilli()
	for _, c := range changes {
		if err := q.UpsertSetting(ctx, db.UpsertSettingParams{Key: c.Key, Value: c.New}); err != nil {
			return nil, err
		}
		if err := q.InsertSettingAudit(ctx, db.InsertSettingAuditParams{
			ID: ulid.Make().String(), Key: c.Key, OldValue: c.Old, NewValue: c.New,
			ChangedBy: sql.NullString{String: by, Valid: by != ""}, ChangedAt: now,
		}); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cache = nil
	s.mu.Unlock()
	return changes, nil
}
