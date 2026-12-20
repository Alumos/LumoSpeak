// Package media 管理聊天图片文件（docs/02 §6、§10）：格式校验、存放路径、
// 按保留天数和总量上限清理，以及清掉库里没有记录的孤儿文件。
package media

import (
	"github.com/oklog/ulid/v2"

	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/image/webp"

	"lumospeak/server/internal/settings"
	"lumospeak/server/internal/store"
)

const (
	MaxEdge       = 1600 // 长边上限（浏览器上传前已缩放）
	MaxImages     = 4    // 每条消息最多几张
	unattachedTTL = time.Hour
)

// IDRe 匹配上传文件的 ID（ULID，不可猜）。
var IDRe = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

func Dir(dataDir string) string { return filepath.Join(dataDir, "media", "images") }

func Path(dataDir, id, ext string) string { return filepath.Join(Dir(dataDir), id+"."+ext) }

func URL(id, ext string) string { return "/api/media/" + id + "." + ext }

// 房间图标和用户头像：浏览器裁成正方形后上传，单独放在 media/icons，换图时删旧文件。
const (
	IconMaxBytes = 256 << 10
	iconMaxEdge  = 512
	iconPrefix   = "/api/media/icons/"
)

func iconPath(dataDir, file string) string { return filepath.Join(dataDir, "media", "icons", file) }

// SaveIcon 校验并保存一张图标，返回它的 URL。
func SaveIcon(dataDir string, b []byte) (string, error) {
	if len(b) > IconMaxBytes {
		return "", errors.New("图片最大 256 KB")
	}
	ext, w, h, err := Check(b)
	if err != nil {
		return "", err
	}
	if w > iconMaxEdge || h > iconMaxEdge {
		return "", errors.New("图片边长不能超过 512 像素")
	}
	file := ulid.Make().String() + "." + ext
	if err := os.MkdirAll(filepath.Dir(iconPath(dataDir, file)), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(iconPath(dataDir, file), b, 0o644); err != nil {
		return "", err
	}
	return iconPrefix + file, nil
}

// RemoveIcon 删除 SaveIcon 保存的文件；不是本站图标的 URL 忽略。
func RemoveIcon(dataDir, url string) {
	file, ok := strings.CutPrefix(url, iconPrefix)
	if !ok {
		return
	}
	if id, ext, _ := strings.Cut(file, "."); IDRe.MatchString(id) && (ext == "webp" || ext == "jpg") {
		_ = os.Remove(iconPath(dataDir, file))
	}
}

var ErrFormat = errors.New("只支持 WebP 或 JPEG 图片")

// Check 读取图片头，返回扩展名和尺寸。
func Check(b []byte) (ext string, w, h int, err error) {
	var cfg image.Config
	switch {
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		ext = "webp"
		cfg, err = webp.DecodeConfig(bytes.NewReader(b))
	case len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		ext = "jpg"
		cfg, err = jpeg.DecodeConfig(bytes.NewReader(b))
	default:
		return "", 0, 0, ErrFormat
	}
	if err != nil {
		return "", 0, 0, ErrFormat
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxEdge || cfg.Height > MaxEdge {
		return "", 0, 0, errors.New("图片长边不能超过 1600 像素")
	}
	return ext, cfg.Width, cfg.Height, nil
}

// Img 是参与清理计算的一张图片。
type Img struct {
	ID, Ext          string
	Bytes, CreatedAt int64
}

// Plan 返回按保留天数和总量上限要删除的图片。imgs 必须按时间从旧到新排列。
func Plan(imgs []Img, v settings.Values, now time.Time) []Img {
	var total int64
	for _, im := range imgs {
		total += im.Bytes
	}
	quota := int64(v.MediaQuotaMB) << 20
	cutoff := int64(0)
	if v.ImageRetentionDays > 0 {
		cutoff = now.AddDate(0, 0, -v.ImageRetentionDays).UnixMilli()
	}
	var del []Img
	for _, im := range imgs {
		if im.CreatedAt >= cutoff && total <= quota {
			break // 后面的都更新，也不超额
		}
		del = append(del, im)
		total -= im.Bytes
	}
	return del
}

func all(ctx context.Context, st *store.Store) ([]Img, error) {
	rows, err := st.Q.ListImagesByAge(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Img, len(rows))
	for i, r := range rows {
		out[i] = Img{r.ID, r.Ext, r.Bytes, r.CreatedAt}
	}
	return out, nil
}

// Preview 按设置 v 计算会删除多少张图片、多少字节。
func Preview(ctx context.Context, st *store.Store, v settings.Values, now time.Time) (n, size int64, err error) {
	imgs, err := all(ctx, st)
	if err != nil {
		return 0, 0, err
	}
	for _, im := range Plan(imgs, v, now) {
		n++
		size += im.Bytes
	}
	return n, size, nil
}

// Remove 删除图片文件（库里的记录由调用方处理）。
func Remove(dataDir, id, ext string) { _ = os.Remove(Path(dataDir, id, ext)) }

// Prune 按当前设置删除过期或超额的图片、一小时内没发出去的上传，以及因此变空的消息。
func Prune(ctx context.Context, st *store.Store, dataDir string, v settings.Values, now time.Time) (int64, error) {
	imgs, err := all(ctx, st)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, im := range Plan(imgs, v, now) {
		if err := st.Q.DeleteAttachment(ctx, im.ID); err != nil {
			return n, err
		}
		Remove(dataDir, im.ID, im.Ext)
		n++
	}
	stale, err := st.Q.DeleteUnattached(ctx, now.Add(-unattachedTTL).UnixMilli())
	if err != nil {
		return n, err
	}
	for _, r := range stale {
		Remove(dataDir, r.ID, r.Ext)
	}
	if n > 0 {
		if _, err := st.Q.DeleteEmptyMessages(ctx); err != nil {
			return n, err
		}
	}
	return n, nil
}

// Sweep 删除库里没有记录的图片文件（消息被整体删除、临时房间销毁时留下的）。
func Sweep(ctx context.Context, st *store.Store, dataDir string, now time.Time) (int, error) {
	ids, err := st.Q.ListAllImageIDs(ctx)
	if err != nil {
		return 0, err
	}
	return SweepDir(Dir(dataDir), ids, now, unattachedTTL)
}

// SweepDir 删除 dir 里不在 ids 中、且放了超过 minAge 的文件（文件名形如 <id>.<ext>）。
// minAge 给还在上传中的临时文件留出时间。
func SweepDir(dir string, ids []string, now time.Time, minAge time.Duration) (int, error) {
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range ents {
		id, _, _ := strings.Cut(e.Name(), ".")
		info, err := e.Info()
		if e.IsDir() || known[id] || err != nil || now.Sub(info.ModTime()) < minAge {
			continue
		}
		if os.Remove(filepath.Join(dir, e.Name())) == nil {
			n++
		}
	}
	return n, nil
}

// Routes 提供图片文件：按不可猜的 ID 公开，内容固定可长期缓存（也可以走 CDN）。
func Routes(mux *http.ServeMux, dataDir string) {
	mux.HandleFunc("GET /api/media/{file}", func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, func(id, ext string) string { return Path(dataDir, id, ext) })
	})
	mux.HandleFunc("GET /api/media/icons/{file}", func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, func(id, ext string) string { return iconPath(dataDir, id+"."+ext) })
	})
}

func serve(w http.ResponseWriter, r *http.Request, path func(id, ext string) string) {
	id, ext, _ := strings.Cut(r.PathValue("file"), ".")
	ctype := map[string]string{"webp": "image/webp", "jpg": "image/jpeg"}[ext]
	if ctype == "" || !IDRe.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	ServeFile(w, r, path(id, ext), ctype)
}

// ServeFile 输出内容随 ID 固定的文件，允许长期缓存（也可以走 CDN）；打不开就 404。
func ServeFile(w http.ResponseWriter, r *http.Request, path, ctype string) {
	f, err := os.Open(path)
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
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Type", ctype)
	http.ServeContent(w, r, "", info.ModTime(), f)
}
