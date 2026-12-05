package friend

import (
	"context"
	"database/sql"
	"fmt"
	"infinitechatgo/common/txctx"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ FriendModel = (*customFriendModel)(nil)

type (
	// FriendModel is an interface to be customized, add more methods here,
	// and implement the added methods in customFriendModel.
	FriendModel interface {
		friendModel
		InsertTx(ctx context.Context, data *Friend) (sql.Result, error)
		UpdateTx(ctx context.Context, data *Friend) error
		DeleteTx(ctx context.Context, id int64) error
		FindListByUserId(ctx context.Context, userId int64) ([]*Friend, error)
		DeleteByBothDirectionsTx(ctx context.Context, usserId, friendId int64) error
		DeleteByBothDirections(ctx context.Context, userId, friendId int64) error
		UpdateStatusByUserIdFriendId(ctx context.Context, userId, friendId, status int64) error
	}

	customFriendModel struct {
		*defaultFriendModel
	}
)

// NewFriendModel returns a model for the database table.
func NewFriendModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) FriendModel {
	return &customFriendModel{
		defaultFriendModel: newFriendModel(conn, c, opts...),
	}
}

// 如果 ctx 中有事务 session 则走事务连接，否则走原来的 CachedConn
func (m *customFriendModel) InsertTx(ctx context.Context, data *Friend) (sql.Result, error) {
	if session := txctx.GetSession(ctx); session != nil {
		query := fmt.Sprintf("insert into %s (%s) values (?, ?, ?, ?, ?)", m.table, friendRowsExpectAutoSet)
		return session.ExecCtx(ctx, query, data.UserId, data.FriendId, data.Status, data.CreatedTime, data.UpdatedTime)
	}
	return m.Insert(ctx, data)
}

// 如果 ctx 中有事务 session 则走事务连接，否则走原来的 CachedConn
func (m *customFriendModel) UpdateTx(ctx context.Context, data *Friend) error {
	if session := txctx.GetSession(ctx); session != nil {
		query := fmt.Sprintf("update %s set %s where `id` = ?", m.table, friendRowsWithPlaceHolder)
		_, err := session.ExecCtx(ctx, query, data.UserId, data.FriendId, data.Status, data.CreatedTime, data.UpdatedTime, data.Id)
		return err
	}
	return m.Update(ctx, data)
}

// 如果 ctx 中有事务 session 则走事务连接，否则走原来的 CachedConn
func (m *customFriendModel) DeleteTx(ctx context.Context, id int64) error {
	if session := txctx.GetSession(ctx); session != nil {
		query := fmt.Sprintf("delete from %s where `id` = ?", m.table)
		_, err := session.ExecCtx(ctx, query, id)
		return err
	}
	return m.Delete(ctx, id)
}

// 根据 userId 查询好友关系列表（不含已删除）
func (m *customFriendModel) FindListByUserId(ctx context.Context, userId int64) ([]*Friend, error) {
	var resp []*Friend
	query := fmt.Sprintf("Select %s from %s where `user_id` = ? and `status` != 2 order by `created_time` desc", friendRows, m.table)

	if session := txctx.GetSession(ctx); session != nil {
		err := session.QueryRowCtx(ctx, &resp, query, userId)
		return resp, err
	}
	err := m.CachedConn.QueryRowNoCacheCtx(ctx, &resp, query, userId)
	return resp, err
}

// 双向删除好友关系
func (m *customFriendModel) DeleteByBothDirections(ctx context.Context, userId, friendId int64) error {
	query := fmt.Sprintf("delete from %s where (`user_id` = ? and `friend_id` = ?) or (`user_id` = ? and `friend_id` = ?)", m.table)
	//执行删除操作
	_, err := m.ExecNoCacheCtx(ctx, query, userId, friendId, friendId, userId)

	// 清空缓存
	keyA := fmt.Sprintf("%s%v:%v", cacheFriendUserIdFriendIdPrefix, userId, friendId)
	keyB := fmt.Sprintf("%s%v:%v", cacheFriendUserIdFriendIdPrefix, friendId, userId)
	_ = m.DelCacheCtx(ctx, keyA, keyB)

	// 返回执行结果与错误
	return err
}

// 双向删除好友关系（事务）
func (m *customFriendModel) DeleteByBothDirectionsTx(ctx context.Context, userId, friendId int64) error {
	// 从上下文获取事务会话对象，判断当前是否处在事务中
	if session := txctx.GetSession(ctx); session != nil {
		// 拼接删除SQL
		// 条件1: user_id=当前用户、friend_id=好友
		// 条件2: user_id=好友、friend_id=当前用户

		query := fmt.Sprintf("delete from %s where (`user_id` = ? and `friend_id` = ?) or (`user_id` = ? and `friend_id` = ?)", m.table)
		_, err := session.ExecCtx(ctx, query, userId, friendId, friendId, userId)
		return err
	}

	// 无事务时，降级调用非事务版删除办法
	return m.DeleteByBothDirections(ctx, userId, friendId)
}

// 按 userId 和 friendId 更新好友关系状态
func (m *customFriendModel) UpdateStatusByUserIdFriendId(ctx context.Context, userId, friendId, status int64) error {
	// 清除缓存key
	friendUserIdFriendIdKey := fmt.Sprintf("%s%v:%v", cacheFriendUserIdFriendIdPrefix, userId, friendId)
	_, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (result sql.Result, err error) {
		query := fmt.Sprintf("update %s set `status` = ?, `updated_time` = now() where `user_id` = ? and `friend_id` = ?", m.table)
		return conn.ExecCtx(ctx, query, status, userId, friendId)
	}, friendUserIdFriendIdKey)
	return err
}
