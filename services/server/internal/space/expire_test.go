package space

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"lumospeak/server/internal/store"
	"lumospeak/server/internal/store/db"
)

func TestExpireRemovesOnlyDueChannels(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "lumo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.DB.ExecContext(ctx, `INSERT INTO users (id, username, display_name, pw_hash, site_role, created_at) VALUES ('u1', 'lumo', 'Lumo', 'x', 'owner', 0)`); err != nil {
		t.Fatal(err)
	}
	s := &Service{St: st}
	if err := s.CreateDefault(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	ids, _ := st.Q.ListSpaceIDs(ctx)
	now := time.Now()
	add := func(id string, exp sql.NullInt64) {
		if err := st.Q.CreateChannel(ctx, db.CreateChannelParams{ID: id, SpaceID: ids[0], Kind: "voice", Name: id, VoiceQuality: "standard", ExpiresAt: exp}); err != nil {
			t.Fatal(err)
		}
	}
	add("due", sql.NullInt64{Int64: now.Add(-time.Second).UnixMilli(), Valid: true})
	add("later", sql.NullInt64{Int64: now.Add(time.Hour).UnixMilli(), Valid: true})
	s.expire(ctx, now)
	if _, err := st.Q.GetChannel(ctx, "due"); err == nil {
		t.Fatal("due channel kept")
	}
	if _, err := st.Q.GetChannel(ctx, "later"); err != nil {
		t.Fatal("later channel removed")
	}
	rows, _ := st.Q.ListChannels(ctx, ids[0])
	if len(rows) != 4 { // 默认 1 文字 + 2 语音 + later
		t.Fatalf("channels left %d", len(rows))
	}
}
