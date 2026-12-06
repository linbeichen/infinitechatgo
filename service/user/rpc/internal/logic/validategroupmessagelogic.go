package logic

import (
	"context"

	"infinitechatgo/service/user/rpc/internal/svc"
	"infinitechatgo/service/user/rpc/user"

	"github.com/zeromicro/go-zero/core/logx"
)

type ValidateGroupMessageLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewValidateGroupMessageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ValidateGroupMessageLogic {
	return &ValidateGroupMessageLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *ValidateGroupMessageLogic) ValidateGroupMessage(in *user.ValidateGroupMessageReq) (*user.MessageValidateResp, error) {
	senderId := in.SenderId
	sessionId := in.SessionId

	// 校验用户状态
	sender, err := l.svcCtx.UserModel.FindOne(l.ctx, senderId)
	if err != nil || sender == nil || sender.State != 0 {
		return &user.MessageValidateResp{
			Allowed:      false,
			RejectReason: "SENDER_DISABLED",
			ErrorCode:    91006,
		}, nil

	}

	// 校验用户会话状态
	userSession, err := l.svcCtx.UserSessionModel.FindOne(l.ctx, senderId, sessionId)
	if err != nil || userSession == nil {
		return &user.MessageValidateResp{
			Allowed:      false,
			RejectReason: "NOT_GROUP_MEMBER",
			ErrorCode:    91005,
		}, nil
	}

	return &user.MessageValidateResp{
		Allowed: true,
	}, nil
}
