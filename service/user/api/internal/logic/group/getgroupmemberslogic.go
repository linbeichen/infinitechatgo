// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package group

import (
	"context"

	dto2 "infinitechatgo/common/model/dto"

	"infinitechatgo/service/user/api/internal/service"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"

	// "infinitechatgo/service/user/api/internal/types/dto"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetGroupMembersLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetGroupMembersLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetGroupMembersLogic {
	return &GetGroupMembersLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetGroupMembersLogic) GetGroupMembers(req *types.GetGroupMembersReq) (resp *dto2.PageResponse[service.GroupMemberDTO], err error) {
	resp = l.svcCtx.GroupService.GetGroupMembers(l.ctx, req.SessionId, req.PageNum, req.PageSize)

	return resp, nil
}
