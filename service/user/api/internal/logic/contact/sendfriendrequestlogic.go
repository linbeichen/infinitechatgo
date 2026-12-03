// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package contact

import (
	"context"
	"strconv"

	"infinitechatgo/common/common"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type SendFriendRequestLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewSendFriendRequestLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SendFriendRequestLogic {
	return &SendFriendRequestLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *SendFriendRequestLogic) SendFriendRequest(req *types.SendFriendRequestReq) (resp bool, err error) {
	senderId, err := strconv.ParseInt(req.UserId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "发送者用户ID格式错误")

	receiverId, err := strconv.ParseInt(req.ReceiveuserId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "接收者用户ID格式错误")

	applyFriendId := l.svcCtx.ApplyFriendService.SendFriendRequest(l.ctx, senderId, receiverId, req.Msg)

	return applyFriendId > 0, nil
}
