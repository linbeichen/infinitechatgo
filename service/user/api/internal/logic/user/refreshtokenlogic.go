// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"

	"infinitechatgo/common/common"
	// "infinitechatgo/common/model/constants"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/constants"
	"infinitechatgo/service/user/api/internal/utils"

	"github.com/zeromicro/go-zero/core/logx"

	"strconv"
)

type RefreshTokenLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRefreshTokenLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RefreshTokenLogic {
	return &RefreshTokenLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RefreshTokenLogic) RefreshToken(req *types.RefreshTokeRequest) (resp string, err error) {
	// RefreshToken 校验
	refreshToken := req.RefreshToken
	// RefreshToken 是否为空
	common.ThrowIf(refreshToken == "", common.ParamsError)

	// 查 Redis 验证 RefreshToken 是否存在
	key := constants.RefreshTokenKeyPrefix + refreshToken
	userIdStr, err := l.svcCtx.Redis.Get(key)
	common.ThrowIf(err != nil || userIdStr == "", common.NotLoginError)

	userId, _ := strconv.ParseInt(userIdStr, 10, 64)

	// 生成新 AccessToken
	newAccessToken := utils.GenerateAccessToken(userId)

	// 存入 Redis
	l.svcCtx.Redis.Setex(constants.AccessTokenKeyPrefix+newAccessToken, userIdStr, constants.AccessTokenExpireMinutes*60)
	common.ThrowIf(err != nil, common.SystemError)
	return newAccessToken, nil
}
