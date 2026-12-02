// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"
	"strconv"

	"infinitechatgo/common/common"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/constants"

	"github.com/zeromicro/go-zero/core/logx"
)

type LogoutLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLogoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LogoutLogic {
	return &LogoutLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *LogoutLogic) Logout(req *types.UserIdRequest) (bool, error) {
	// 清除 Refresh Token 相关
	refreshToken, err := l.svcCtx.Redis.Get(constants.UserRefreshTokenKeyPrefix + strconv.FormatInt(req.UserId, 10))
	common.ThrowIf(err != nil, common.SystemError)
	if refreshToken != "" {
		l.svcCtx.Redis.Del(constants.RefreshTokenKeyPrefix + refreshToken)
	}

	l.svcCtx.Redis.Del(constants.UserRefreshTokenKeyPrefix + strconv.FormatInt(req.UserId, 10))

	accessToken, err := l.svcCtx.Redis.Get(constants.AccessTokenKeyPrefix + strconv.FormatInt(req.UserId, 10))
	common.ThrowIf(err != nil, common.SystemError)
	if accessToken != "" {
		l.svcCtx.Redis.Del(constants.AccessTokenKeyPrefix + accessToken)
	}
	l.svcCtx.Redis.Del(constants.AccessTokenKeyPrefix + strconv.FormatInt(req.UserId, 10))

	l.svcCtx.Redis.Hdel("wsServerUri", strconv.FormatInt(req.UserId, 10))

	return true, nil
}
