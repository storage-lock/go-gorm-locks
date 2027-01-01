package gorm_locks

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// 连接管理器的资源语义（对应 gorm_connection_manager.go 里的三条决策注释）：
//  1. Take 每次返回同一个共享池句柄，不 Close；
//  2. Return 是 no-op，不 Close（否则下一次 Take 会拿到已关闭的池）；
//  3. Shutdown 不关池，池生命周期归应用。
func TestGormConnectionManager_SharePoolContract(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:gorm_cm_contract.db?mode=memory"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	defer sqlDB.Close()

	cm := NewGormConnectionManager(db)
	ctx := context.Background()

	first, err := cm.Take(ctx)
	require.NoError(t, err)
	second, err := cm.Take(ctx)
	require.NoError(t, err)
	assert.Same(t, first, second, "Take 必须返回同一个共享池句柄")

	// Return 之后池必须仍然可用
	require.NoError(t, cm.Return(ctx, first))
	require.NoError(t, first.PingContext(ctx))

	// Shutdown 之后池仍然可用（连接管理器只是借用者）
	require.NoError(t, cm.Shutdown(ctx))
	require.NoError(t, first.PingContext(ctx))
}

// nil gorm.DB 时 Take 必须返回错误而不是把 nil 往回传（nil 句柄进 SqlBasedStorage
// 会在 QueryContext 上直接 SIGSEGV，见 go-sql-based-storage 的 nil db 守卫）。
func TestGormConnectionManager_NilDB(t *testing.T) {
	cm := NewGormConnectionManager(nil)
	got, err := cm.Take(context.Background())
	if err == nil {
		t.Fatal("nil gorm.DB 时 Take 必须报错")
	}
	if got != nil {
		t.Fatal("出错时不应返回非 nil 句柄")
	}
}
