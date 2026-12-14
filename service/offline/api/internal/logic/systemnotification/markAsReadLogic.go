// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package systemnotification

import (
	"context"
	"errors"

	"infinitechatgo/common/common"
	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"
	"infinitechatgo/service/offline/model/system_notification"

	"github.com/zeromicro/go-zero/core/logx"
)

type MarkAsReadLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMarkAsReadLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkAsReadLogic {
	return &MarkAsReadLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *MarkAsReadLogic) MarkAsRead(req *types.MarkAsReadReq) (resp bool, err error) {
	common.ThrowIfWithMsg(req.UserId <= 0, common.ParamsError, "用户ID错误")
	common.ThrowIfWithMsg(req.NotificationId <= 0, common.ParamsError, "通知ID错误")

	// 查询 notification 是否存在
	notification, err := l.svcCtx.SystemNotificationModel.FindOne(l.ctx, req.NotificationId)

	if err != nil || notification == nil {
		if errors.Is(err, system_notification.ErrNotFound) {
			return false, common.NotFoundError
		}
		return false, err
	}

	// 检查请求传入用户是否是通知接收者
	if notification.ReceiverId != req.UserId {
		return false, common.ForbiddenError
	}

	//已读幂等：如果已经是已读状态，直接返回成功
	if notification.IsRead == 1 {
		common.Infof("通知已经是已读状态，跳过，通知ID: %d, 用户ID: %d\n", req.NotificationId, req.UserId)
		return true, nil
	}

	// 标记为已读
	affected, err := l.svcCtx.SystemNotificationModel.MarkAsRead(l.ctx, req.UserId, req.NotificationId)
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}
