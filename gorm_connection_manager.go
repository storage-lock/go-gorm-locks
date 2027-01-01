package gorm_locks

import (
	"context"
	"fmt"
	"database/sql"
	"github.com/storage-lock/go-storage"
	"gorm.io/gorm"
)

// GormConnectionManager 从Gorm（https://github.com/go-gorm/gorm）获取数据库连接，如果当前项目是引入的gorm的话则可以与其复用数据库连接资源
//
// 单测见 gorm_coverage_test.go（构造函数/Take/Return/Shutdown 与端到端加解锁）。
type GormConnectionManager struct {
	db *gorm.DB
}

var _ storage.ConnectionManager[*sql.DB] = &GormConnectionManager{}

func NewGormConnectionManager(db *gorm.DB) *GormConnectionManager {
	return &GormConnectionManager{
		db: db,
	}
}

func (x *GormConnectionManager) Name() string {
	return "gorm-connection-manager"
}

// Take 返回 gorm 底层的 *sql.DB（连接池句柄，不是单条连接）。
//
// 结论（历史遗留的待办已按此结论关闭）：不 Close，也不会泄漏。gorm.DB() 返回的是共享的池对象，
// 关闭它会把调用方（gorm 自己）的连接池一起关掉；SqlBasedStorage 每次操作
// Take→用→Return 拿到的都是同一个句柄，Return 不做任何事即可。
// 真正需要 Close 的时机只有调用方自己决定关闭存储（见 Shutdown 的说明）。
func (x *GormConnectionManager) Take(ctx context.Context) (*sql.DB, error) {
	// nil 守卫：gorm.DB.DB() 在 nil 接收者上会直接 nil 解引用 panic（打挂进程），
	// 而 sql.DB 句柄交回 nil 又会让上层 QueryContext 段错误。这里统一改报错误。
	if x.db == nil {
		return nil, fmt.Errorf("gorm connection manager: gorm.DB is nil")
	}
	return x.db.DB()
}

// Return 不替换也不 Close 连接：连接池归 gorm 所有，归还语义由 database/sql 的池内
// 连接复用本身保证（每次 Query/Exec 结束即自动放回）。这里保持 no-op 是刻意的——
// 若在此 Close，下一次 Take 会拿到已关闭的池，锁操作全部失败。
func (x *GormConnectionManager) Return(ctx context.Context, db *sql.DB) error {
	return nil
}

// Shutdown 不关闭 gorm 的连接池：连接管理器只是"借用者"，gorm.DB 的生命周期由创建它的
// 应用负责（应用退出时由 gorm 自己的 Close 或进程退出释放）。在这里关掉会连累应用里
// 其它复用同一 gorm.DB 的代码。需要显式释放时，由应用在关闭整体资源时调用 sqlDB.Close。
func (x *GormConnectionManager) Shutdown(ctx context.Context) error {
	return nil
}
