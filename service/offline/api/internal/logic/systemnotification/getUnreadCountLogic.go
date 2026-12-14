// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package systemnotification

import (
	"context"

	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetUnreadCountLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetUnreadCountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUnreadCountLogic {
	return &GetUnreadCountLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetUnreadCountLogic) GetUnreadCount(req *types.GetUnreadCountReq) (map[string]int64, error) {

	count, err := l.svcCtx.SystemNotificationModel.CountUnreadByReceiverId(l.ctx, req.UserId)
	if err != nil {
		return nil, err
	}

	return map[string]int64{"count": count}, nil
}
