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

type DeleteFriendLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewDeleteFriendLogic(ctx context.Context, svcCtx *svc.ServiceContext) *DeleteFriendLogic {
	return &DeleteFriendLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *DeleteFriendLogic) DeleteFriend(req *types.UserIdAndReceiveuserIdReq) (resp bool, err error) {
	userId, e := strconv.ParseInt(req.UserId, 10, 64)
	common.ThrowIfWithMsg(e != nil, common.ParamsError, "用户ID格式错误")

	friendId, e := strconv.ParseInt(req.ReceiveuserId, 10, 64)
	common.ThrowIfWithMsg(e != nil, common.ParamsError, "好友ID格式错误")

	result := l.svcCtx.FriendService.DeleteFriend(l.ctx, userId, friendId)

	return result, nil
}
