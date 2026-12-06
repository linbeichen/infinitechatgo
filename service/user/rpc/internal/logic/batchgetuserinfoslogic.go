package logic

import (
	"context"

	"infinitechatgo/service/user/rpc/internal/svc"
	"infinitechatgo/service/user/rpc/user"

	"github.com/zeromicro/go-zero/core/logx"
)

type BatchGetUserInfosLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewBatchGetUserInfosLogic(ctx context.Context, svcCtx *svc.ServiceContext) *BatchGetUserInfosLogic {
	return &BatchGetUserInfosLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

func (l *BatchGetUserInfosLogic) BatchGetUserInfos(in *user.BatchGetUserInfosReq) (*user.BatchGetUserInfosResp, error) {
	if len(in.UserIds) == 0 {
		return &user.BatchGetUserInfosResp{}, nil
	}

	users := make([]*user.BatchUserInfoItem, 0, len(in.UserIds))
	for _, userId := range in.UserIds {
		u, err := l.svcCtx.UserModel.FindOne(l.ctx, userId)
		if err != nil || u == nil {
			continue
		}
		users = append(users, &user.BatchUserInfoItem{
			UserId:   u.UserId,
			Nickname: u.Nickname,
			Avatar:   u.Avatar,
		})
	}

	return &user.BatchGetUserInfosResp{Users: users}, nil
}
