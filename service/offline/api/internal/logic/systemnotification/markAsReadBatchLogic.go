// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package systemnotification

import (
	"context"

	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type MarkAsReadBatchLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewMarkAsReadBatchLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MarkAsReadBatchLogic {
	return &MarkAsReadBatchLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *MarkAsReadBatchLogic) MarkAsReadBatch(req *types.MarkAsReadBatchReq) (resp int32, err error) {
	affected, err := l.svcCtx.SystemNotificationModel.MarkAsReadBatch(l.ctx, req.UserId, req.NotificationIds)
	if err != nil {
		return 0, err
	}
	return int32(affected), nil
}
