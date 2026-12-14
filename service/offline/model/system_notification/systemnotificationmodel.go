package system_notification

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ SystemNotificationModel = (*customSystemNotificationModel)(nil)

type (
	// SystemNotificationModel is an interface to be customized, add more methods here,
	// and implement the added methods in customSystemNotificationModel.
	SystemNotificationModel interface {
		systemNotificationModel
		FindUnreadByReceiverId(ctx context.Context, receiverId int64, offset, limit int) ([]SystemNotification, error)
		CountUnreadByReceiverId(ctx context.Context, receiverId int64) (int64, error)
		MarkAsRead(ctx context.Context, userId, notificationId int64) (int64, error)
		MarkAsReadBatch(ctx context.Context, userId int64, ids []int64) (int64, error)
		MarkAllAsRead(ctx context.Context, userId int64) (int64, error)
	}

	customSystemNotificationModel struct {
		*defaultSystemNotificationModel
	}
)

// NewSystemNotificationModel returns a model for the database table.
func NewSystemNotificationModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) SystemNotificationModel {
	return &customSystemNotificationModel{
		defaultSystemNotificationModel: newSystemNotificationModel(conn, c, opts...),
	}
}

func (m *customSystemNotificationModel) FindUnreadByReceiverId(ctx context.Context, receiverId int64, offset, limit int) ([]SystemNotification, error) {
	var notifications []SystemNotification
	query := fmt.Sprintf("SELECT id, message_id, receiver_id, type, content, is_read, created_time, updated_time FROM %s WHERE `receiver_id` = ? AND `is_read` = 0 ORDER BY `created_time` DESC LIMIT ?, ?", m.table)
	m.QueryRowsNoCacheCtx(ctx, &notifications, query, receiverId, offset, limit)
	return notifications, nil
}

func (m *customSystemNotificationModel) CountUnreadByReceiverId(ctx context.Context, receiverId int64) (int64, error) {
	var count int64
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE `receiver_id` = ? AND `is_read` = 0", m.table)
	m.QueryRowsNoCacheCtx(ctx, &count, query, receiverId)
	return count, nil
}

// MarkAsRead 单条记录标记已读
func (m *customSystemNotificationModel) MarkAsRead(ctx context.Context, userId, notificationId int64) (int64, error) {
	// query := fmt.Sprintf("UPDATE %s SET `is_read` = 1 WHERE `id` = ? AND `receiver_id` = ?", m.table)
	query := fmt.Sprintf("UPDATE %s SET `is_read` = 1 and `updated_time` = NOW() WHERE `id` = ? AND `receiver_id` = ? AND `is_read` = 0", m.table)
	res, err := m.ExecNoCacheCtx(ctx, query, notificationId, userId)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// 批量标记已读
func (m *customSystemNotificationModel) MarkAsReadBatch(ctx context.Context, userId int64, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	// 拼接in子句和 sqlx 参数列表
	placeholders := ""
	args := make([]interface{}, 0, len(ids)+1)
	args = append(args, userId)
	for i, id := range ids {
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		args = append(args, id)
	}

	query := fmt.Sprintf(
		"UPDATE %s SET is_read = 1, updated_time = NOW() WHERE receiver_id = ? AND is_read = 0 AND id IN (%s)",
		m.table, placeholders,
	)
	res, err := m.ExecNoCacheCtx(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// MarkAllAsRead 标记所有未读记录为已读
func (m *customSystemNotificationModel) MarkAllAsRead(ctx context.Context, userId int64) (int64, error) {
	query := fmt.Sprintf(
		"UPDATE %s SET is_read = 1, updated_time = NOW() WHERE receiver_id = ? AND is_read = 0",
		m.table,
	)
	res, err := m.ExecNoCacheCtx(ctx, query, userId)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
