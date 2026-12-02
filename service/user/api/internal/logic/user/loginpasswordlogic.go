// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"
	"errors"
	"strconv"

	"infinitechatgo/common/common"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type LoginPasswordLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewLoginPasswordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginPasswordLogic {
	return &LoginPasswordLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *LoginPasswordLogic) LoginPassword(req *types.LoginPasswordRequest) (resp *types.LoginResponse, err error) {
	user, err := l.svcCtx.UserService.GetUser(req.Account)
	if err != nil {
		// 判定错误类型
		if errors.Is(err, sqlx.ErrNotFound) {
			return nil, common.UserNotExists
		}
		return nil, common.WrapError(common.SystemError, err)
	}
	if user == nil {
		return nil, common.UserNotExists
	}

	// 验证密码是否正确
	encryptedPassword := l.svcCtx.UserService.EncryptPassword(req.Password)
	if user.Password != encryptedPassword {
		return nil, common.LoginError
	}

	twoToken := l.svcCtx.UserService.GetTwoToken(user.UserId)

	wsServerUri := l.svcCtx.WsServerLocator.GetWsServerUri(strconv.FormatInt(user.UserId, 10))
	l.svcCtx.Redis.Hset("wsServerUri", strconv.FormatInt(user.UserId, 10), wsServerUri)

	return &types.LoginResponse{
		UserId:       user.UserId,
		Account:      req.Account,
		Nickname:     user.Nickname,
		Avatar:       user.Avatar,
		Gender:       int32(user.Gender),
		Description:  user.Description.String,
		Token:        twoToken.AccessToken,
		RefreshToken: twoToken.RefreshToken,
		WsServerUri:  wsServerUri,
	}, nil
}
