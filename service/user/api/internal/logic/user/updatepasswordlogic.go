// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"
	"errors"

	"infinitechatgo/common/common"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/constants"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type UpdatePasswordLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewUpdatePasswordLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdatePasswordLogic {
	return &UpdatePasswordLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *UpdatePasswordLogic) UpdatePassword(req *types.UserUpdateRequest) (string, error) {
	user, err := l.svcCtx.UserService.GetUser(req.Account)
	common.ThrowIf(err != nil && !errors.Is(err, sqlx.ErrNotFound), common.SystemError)
	common.ThrowIf(user == nil, common.UserNotExists)

	// 判断验证码是否正确
	codeKey := ""
	if constants.PhoneRegex.MatchString(req.Account) { // 电话号码
		codeKey = constants.LoginCodePhonePrefix + req.Account
	} else { // 邮箱
		codeKey = constants.LoginCodeEmailPrefix + req.Account
	}
	code, err := l.svcCtx.Redis.Get(codeKey)
	common.ThrowIf(err != nil, common.SystemError)
	common.ThrowIf(code == "" || code != req.Code, common.LoginErrorCode)
	common.ThrowIf(req.Password != req.ConfirmPassword, common.LoginPasswordError)
	// 密码加密
	encryptedPassword := l.svcCtx.UserService.EncryptPassword(req.Password)
	user.Password = encryptedPassword
	l.svcCtx.UserService.UpdatePassword(user)
	return constants.SmsUpdatePasswordSuccessMsg, nil
}
