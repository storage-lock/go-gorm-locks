package gorm_locks

import (
	"context"
	"database/sql"
	"fmt"
	sqldb_storage "github.com/storage-lock/go-sqldb-storage"
	"github.com/storage-lock/go-storage"
	storage_lock_factory "github.com/storage-lock/go-storage-lock-factory"
	"gorm.io/gorm"
)

type GormLockFactory struct {
	db *gorm.DB
	*storage_lock_factory.StorageLockFactory[*sql.DB]
}

func NewGormLockFactory(db *gorm.DB) (*GormLockFactory, error) {
	return NewGormLockFactoryWithOptions(context.Background(), db, nil)
}

// NewGormLockFactoryWithOptions 与 NewGormLockFactory 相同，额外透传底层 Storage
// 的可选参数。
//
// T4 底座审查：本包装结构体只有 *gorm.DB，没有地方放 TimeProvider，于是经由
// sqldb_storage.NewStorageByDriverName 建出来的 Storage 只能用数据库服务端时钟。
// 需要换 NTP（多机/容器时钟漂移）或想统一时间口径时用本入口。
// storageOptions 可为 nil（等价于 NewGormLockFactory）。
func NewGormLockFactoryWithOptions(ctx context.Context, db *gorm.DB, storageOptions *sqldb_storage.SqlDbStorageOptions) (*GormLockFactory, error) {
	if db == nil {
		return nil, fmt.Errorf("db can not nil")
	}

	connectionManager := NewGormConnectionManager(db)

	s, err := CreateStorageForGormDbWithOptions(ctx, db, connectionManager, storageOptions)
	if err != nil {
		return nil, err
	}

	factory := storage_lock_factory.NewStorageLockFactory[*sql.DB](s, connectionManager)

	return &GormLockFactory{
		db:                 db,
		StorageLockFactory: factory,
	}, nil
}

// CreateStorageForGormDb 尝试从GORM创建Storage
func CreateStorageForGormDb(db *gorm.DB, connectionManager storage.ConnectionManager[*sql.DB]) (storage.Storage, error) {
	return CreateStorageForGormDbWithOptions(context.Background(), db, connectionManager, nil)
}

// CreateStorageForGormDbWithOptions 同 CreateStorageForGormDb，可透传 Storage 可选参数。
func CreateStorageForGormDbWithOptions(ctx context.Context, db *gorm.DB, connectionManager storage.ConnectionManager[*sql.DB], storageOptions *sqldb_storage.SqlDbStorageOptions) (storage.Storage, error) {
	// 导出入口：调用方可能直接传 nil（本函数会用 db.Name()/db.DB 等字段，nil 时 panic）
	if db == nil {
		return nil, fmt.Errorf("db can not nil")
	}

	// 先尝试根据驱动名称创建
	s, err := sqldb_storage.NewStorageByDriverNameWithOptions(ctx, db.Name(), connectionManager, storageOptions)
	if s != nil && err == nil {
		return s, nil
	}

	// 再然后根据识别出来的名称创建
	sqlDb, err := db.DB()
	if err != nil {
		return nil, err
	}
	return sqldb_storage.NewStorageBySqlDbWithOptions(ctx, sqlDb, connectionManager, storageOptions)
}
