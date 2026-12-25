package gorm_locks

import (
	"context"
	"testing"
	"time"

	storage_lock "github.com/storage-lock/go-storage-lock"
	"github.com/stretchr/testify/assert"
)

// T4：本包此前只有 构造函数 返回工厂，缺少与其它 18 个 locks 仓对齐的包级
// WithOptions 入口——调用方想注入 TimeProvider（对象存储/时钟不同步的 SQL 等场景
// 的必要条件）只能自己拿工厂再 CreateLockWithOptions。这里验证入口真的把 options
// 交给了底层（租约等选项生效），而不只是创建了一把默认锁。

func TestNewGormLock_EndToEnd(t *testing.T) {
	ctx := context.Background()
	lock, err := NewGormLock(ctx, testGormDB(t), "t4-NewGormLock-default")
	assert.NoError(t, err)
	assert.NotNil(t, lock)
	assert.NoError(t, lock.Lock(ctx, "owner-1"))
	assert.NoError(t, lock.UnLock(ctx, "owner-1"))
}

func TestNewGormLockWithOptions_AppliesOptions(t *testing.T) {
	ctx := context.Background()
	options := storage_lock.NewStorageLockOptionsWithLockId("t4-NewGormLockWithOptions-opt")
	// 缩短租约，让"选项确实被采用"可观测（默认是 5min）。
	// 续租间隔必须一起调小：校验要求 max(1s, LeaseExpireAfter/3) <=
	// LeaseExpireAfter - LeaseRefreshInterval。
	options.SetLeaseExpireAfter(6 * time.Second)
	options.SetLeaseRefreshInterval(2 * time.Second)

	lock, err := NewGormLockWithOptions(ctx, testGormDB(t), options)
	assert.NoError(t, err)
	assert.NotNil(t, lock)
	assert.NoError(t, lock.Lock(ctx, "owner-1"))

	ttl, err := lock.TTL(ctx, "owner-1")
	assert.NoError(t, err)
	assert.LessOrEqual(t, ttl, 6*time.Second, "自定义租约没有被采用：options 没有传到底层")

	assert.NoError(t, lock.UnLock(ctx, "owner-1"))
}

func TestNewGormLock_NilDbRejected(t *testing.T) {
	_, err := NewGormLock(context.Background(), nil, "t4-nil-db")
	assert.Error(t, err)
	_, err = NewGormLockWithOptions(context.Background(), nil, storage_lock.NewStorageLockOptionsWithLockId("t4-nil-db-opt"))
	assert.Error(t, err)
}
