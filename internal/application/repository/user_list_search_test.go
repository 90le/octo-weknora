package repository

import (
	"context"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func seedListUser(t *testing.T, db *gorm.DB, id, username, email string, active bool) {
	t.Helper()
	user := &types.User{
		ID: id, Username: username, Email: email,
		PasswordHash: "hash", IsActive: true,
	}
	require.NoError(t, NewUserRepository(db).CreateUser(context.Background(), user))
	if !active {
		require.NoError(t, db.Model(user).Update("is_active", false).Error)
	}
}

// The platform user list filters on the server so accounts beyond the first
// page are reachable from the search box.
func TestListUsersFiltersByUsernameOrEmail(t *testing.T) {
	userStatusBackends(t, func(t *testing.T, db *gorm.DB) {
		ctx := context.Background()
		repo := NewUserRepository(db)
		seedListUser(t, db, "u1", "alice", "alice@example.com", true)
		seedListUser(t, db, "u2", "bob", "bob@example.com", true)
		seedListUser(t, db, "u3", "Carol_X", "carol@example.com", false)
		seedListUser(t, db, "u4", "dave", "dave%test@example.com", true)

		ids := func(query string) []string {
			t.Helper()
			users, err := repo.ListUsers(ctx, query, 0, 50)
			require.NoError(t, err)
			out := make([]string, 0, len(users))
			for _, u := range users {
				out = append(out, u.ID)
			}
			return out
		}

		// 大小写不敏感，用户名与邮箱都参与匹配
		require.ElementsMatch(t, []string{"u1"}, ids("alice"))
		require.ElementsMatch(t, []string{"u1"}, ids("ALICE"))
		// 按邮箱匹配：@example.com 是每个账号共有的后缀，四个都要命中
		require.ElementsMatch(t, []string{"u1", "u2", "u3", "u4"}, ids("@example.com"))
		require.ElementsMatch(t, []string{"u2"}, ids("bob@example.com"))

		// 被禁用的账号也要能搜到，管理员才能找到它并重新启用
		require.ElementsMatch(t, []string{"u3"}, ids("carol"))

		// LIKE 通配符按字面量处理，不能匹配任意字符
		require.ElementsMatch(t, []string{"u3"}, ids("_"), "下划线应作为字面量")
		require.ElementsMatch(t, []string{"u4"}, ids("%"), "百分号应作为字面量")

		// 空查询就是普通列表
		require.Len(t, ids(""), 4)
		require.Len(t, ids("   "), 4)

		require.Empty(t, ids("nobody"))
	})
}

// Ties on created_at must not shuffle between pages, otherwise pagination can
// show the same row twice and skip another.
func TestListUsersBreaksCreatedAtTiesDeterministically(t *testing.T) {
	userStatusBackends(t, func(t *testing.T, db *gorm.DB) {
		ctx := context.Background()
		repo := NewUserRepository(db)
		seedListUser(t, db, "a-tie", "tie-a", "a@example.com", true)
		seedListUser(t, db, "b-tie", "tie-b", "b@example.com", true)
		// 同一时间戳
		require.NoError(t, db.Model(&types.User{}).Where("1 = 1").
			Update("created_at", "2026-01-01 00:00:00").Error)

		for attempt := 0; attempt < 3; attempt++ {
			users, err := repo.ListUsers(ctx, "", 0, 50)
			require.NoError(t, err)
			require.Len(t, users, 2)
			require.Equal(t, "a-tie", users[0].ID, "同一时间戳时应按 id 升序，保证翻页稳定")
			require.Equal(t, "b-tie", users[1].ID)
		}
	})
}

// The filter must combine with pagination rather than being applied after it.
func TestListUsersAppliesTheFilterBeforePaging(t *testing.T) {
	userStatusBackends(t, func(t *testing.T, db *gorm.DB) {
		ctx := context.Background()
		repo := NewUserRepository(db)
		seedListUser(t, db, "u1", "alice-one", "one@example.com", true)
		seedListUser(t, db, "u2", "bob", "bob@example.com", true)
		seedListUser(t, db, "u3", "alice-two", "two@example.com", true)

		users, err := repo.ListUsers(ctx, "alice", 0, 1)
		require.NoError(t, err)
		require.Len(t, users, 1, "过滤后的第一页应有一条")

		users, err = repo.ListUsers(ctx, "alice", 1, 1)
		require.NoError(t, err)
		require.Len(t, users, 1, "过滤后的第二页也应有结果")
	})
}
