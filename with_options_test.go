package gorm_locks

import (
	"context"
	"testing"
	"time"

	sqldb_storage "github.com/storage-lock/go-sqldb-storage"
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

// t4CountingTimeProvider 固定时间源，记录调用次数。
type t4CountingTimeProvider struct {
	value time.Time
	calls int
}

func (x *t4CountingTimeProvider) GetTime(ctx context.Context) (time.Time, error) {
	x.calls++
	return x.value, nil
}

// T4：ORM 封装的包装结构体（gorm.DB 等）没有地方放 TimeProvider，此前经由
// sqldb_storage 建出的 Storage 只能用数据库服务端时钟，Sweep/SweepStale
// （走 storage.GetTime）也一并锁死在数据库时钟上。这里验证新的
// NewGormLockFactoryWithOptions 真的把时间源落到了 Storage 一层。
func TestNewGormLockFactoryWithOptions_StorageTimeProvider(t *testing.T) {
	ctx := context.Background()
	injected := time.Date(2026, 12, 25, 12, 0, 0, 123456789, time.UTC)
	provider := &t4CountingTimeProvider{value: injected}

	factory, err := NewGormLockFactoryWithOptions(ctx, testGormDB(t),
		sqldb_storage.NewSqlDbStorageOptions().SetTimeProvider(provider))
	assert.NoError(t, err)
	assert.NotNil(t, factory)
	defer func() { assert.NoError(t, factory.Shutdown(ctx)) }()

	got, err := factory.Storage.GetTime(ctx)
	assert.NoError(t, err)
	assert.Equal(t, injected, got, "TimeProvider 没有落到 Storage 层：Sweep 仍会用数据库时钟")
	assert.Equal(t, 1, provider.calls)

	// 旧入口不受影响：不传 options 时仍走数据库自身时间（秒级，不会等于注入的纳秒值）
	defaultFactory, err := NewGormLockFactory(testGormDB(t))
	assert.NoError(t, err)
	gotDefault, err := defaultFactory.Storage.GetTime(ctx)
	assert.NoError(t, err)
	assert.NotEqual(t, injected, gotDefault)
}

func TestNewGormLockWithStorageOptions_EndToEnd(t *testing.T) {
	ctx := context.Background()
	injected := time.Date(2026, 12, 25, 12, 30, 0, 0, time.UTC)
	provider := &t4CountingTimeProvider{value: injected}

	lock, err := NewGormLockWithStorageOptions(ctx, testGormDB(t), "t4-gorm-storage-options",
		sqldb_storage.NewSqlDbStorageOptions().SetTimeProvider(provider), nil)
	assert.NoError(t, err)
	assert.NotNil(t, lock)
	assert.NoError(t, lock.Lock(ctx, "owner-1"))
	assert.NoError(t, lock.UnLock(ctx, "owner-1"))
}
