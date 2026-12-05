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

type UnblockFriendLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUnblockFriendLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UnblockFriendLogic {
	return &UnblockFriendLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UnblockFriendLogic) UnblockFriend(req *types.UserIdAndReceiveuserIdReq) (resp bool, err error) {
	userId, err := strconv.ParseInt(req.UserId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "用户ID格式错误")

	friendId, err := strconv.ParseInt(req.ReceiveuserId, 10, 64)
	common.ThrowIfWithMsg(err != nil, common.ParamsError, "好友ID格式错误")

	resp = l.svcCtx.FriendService.UnblockFriend(l.ctx, userId, friendId)

	return resp, nil
}
