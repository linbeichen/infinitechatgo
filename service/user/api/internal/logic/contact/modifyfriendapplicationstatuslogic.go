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

type ModifyFriendApplicationStatusLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewModifyFriendApplicationStatusLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ModifyFriendApplicationStatusLogic {
	return &ModifyFriendApplicationStatusLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *ModifyFriendApplicationStatusLogic) ModifyFriendApplicationStatus(req *types.ModifyFriendApplicationStatusReq) (resp interface{}, err error) {
	userId, e := strconv.ParseInt(req.UserId, 10, 64)
	common.ThrowIfWithMsg(e != nil, common.ParamsError, "用户ID格式错误")

	status, e := strconv.ParseInt(req.Status, 10, 64)
	common.ThrowIfWithMsg(e != nil, common.ParamsError, "状态格式错误")

	receiverIds := make([]int64, 0, len(req.ReceiveuserIds))
	for _, idStr := range req.ReceiveuserIds {
		id, e := strconv.ParseInt(idStr, 10, 64)
		common.ThrowIfWithMsg(e != nil, common.ParamsError, "好友ID格式错误")
		receiverIds = append(receiverIds, id)
	}

	resp = l.svcCtx.ApplyFriendService.ModifyApplicationStatus(l.ctx, userId, receiverIds, status)

	return resp, nil
}
