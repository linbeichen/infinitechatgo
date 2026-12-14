// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package systemnotification

import (
	"context"

	"infinitechatgo/common/model/dto"
	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"
	"infinitechatgo/service/offline/model/system_notification"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUnreadNotificationsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetUnreadNotificationsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUnreadNotificationsLogic {
	return &GetUnreadNotificationsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetUnreadNotificationsLogic) GetUnreadNotifications(req *types.GetUnreadNotificationsReq) (*dto.PageResponse[system_notification.SystemNotification], error) {
	offset := int((req.PageNum - 1) * req.PageSize)
	limit := int(req.PageSize)
	userId := req.UserId
	notifications, err := l.svcCtx.SystemNotificationModel.FindUnreadByReceiverId(l.ctx, userId, offset, limit)
	if err != nil {
		return nil, err
	}

	total, _ := l.svcCtx.SystemNotificationModel.CountUnreadByReceiverId(l.ctx, userId)

	records := make([]system_notification.SystemNotification, 0, len(notifications))

	for _, n := range notifications {
		records = append(records, system_notification.SystemNotification{
			Id:          n.Id,
			MessageId:   n.MessageId,
			ReceiverId:  n.ReceiverId,
			Type:        n.Type,
			Content:     n.Content,
			IsRead:      n.IsRead,
			CreatedTime: n.CreatedTime,
			UpdatedTime: n.UpdatedTime,
		})
	}
	return dto.NewPageResponse(records, total, int(req.PageNum), int(req.PageSize)), nil
}
