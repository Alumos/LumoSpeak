package dj

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var audioExt = map[string]bool{
	".mp3": true, ".flac": true, ".ogg": true, ".opus": true, ".m4a": true,
	".aac": true, ".wav": true, ".webm": true, ".wma": true, ".ape": true,
}

const maxLibrary = 50000

// Item 是曲库里的一首歌，ID 是相对 /music 的路径。
type Item struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Library 是只读挂载的本地曲库，扫描结果缓存一分钟。
type Library struct {
	Dir string

	mu      sync.Mutex
	items   []Item
	index   map[string]bool
	scanned time.Time
}

func titleOf(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func (l *Library) scan(force bool) {
	if !force && time.Since(l.scanned) < time.Minute {
		return
	}
	var items []Item
	index := map[string]bool{}
	if l.Dir != "" {
		_ = filepath.WalkDir(l.Dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(items) >= maxLibrary {
				return nil
			}
			if d.IsDir() {
				if p != l.Dir && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			// 不跟随符号链接，避免越出 /music
			if !d.Type().IsRegular() || !audioExt[strings.ToLower(filepath.Ext(p))] {
				return nil
			}
			rel, err := filepath.Rel(l.Dir, p)
			if err != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			items = append(items, Item{ID: rel, Title: titleOf(rel)})
			index[rel] = true
			return nil
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	l.items, l.index, l.scanned = items, index, time.Now()
}

// Search 按路径里的子串（不分大小写）查找，最多返回 limit 条。
func (l *Library) Search(q string, limit int) []Item {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.scan(false)
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Item{}
	for _, it := range l.items {
		if q == "" || strings.Contains(strings.ToLower(it.ID), q) {
			out = append(out, it)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// Resolve 把曲库 ID 换成磁盘路径；只接受扫描到的文件。
func (l *Library) Resolve(id string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.scan(false)
	if !l.index[id] {
		l.scan(true) // 站长刚放进去的新文件
	}
	if !l.index[id] {
		return "", false
	}
	return filepath.Join(l.Dir, filepath.FromSlash(id)), true
}
