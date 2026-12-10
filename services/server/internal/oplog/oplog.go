// Package oplog 记录管理操作（删房间、删频道、改用户、踢人、移动……），在后台“操作记录”里显示。
package oplog

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/oklog/ulid/v2"

	"lumospeak/server/internal/auth"
	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

// Write 记一条操作；写失败只打日志，不影响操作本身。target 是被操作对象的可读名字。
func Write(ctx context.Context, st *store.Store, actor *auth.User, action, target, detail string) {
	p := db.InsertAdminLogParams{ID: ulid.Make().String(), At: time.Now().UnixMilli(), Action: action, Target: target, Detail: detail}
	if actor != nil {
		p.ActorID = sql.NullString{String: actor.ID, Valid: true}
		p.ActorName = actor.DisplayName
	}
	if err := st.Q.InsertAdminLog(ctx, p); err != nil {
		slog.Warn("admin log", "action", action, "err", err)
	}
}
