// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"
	"strconv"

	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
)

type RefreshUriLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewRefreshUriLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RefreshUriLogic {
	return &RefreshUriLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *RefreshUriLogic) RefreshUri(req *types.UserIdRequest) (string, error) {
	wsServerUri := l.svcCtx.WsServerLocator.GetWsServerUri(strconv.FormatInt(req.UserId, 10))
	l.svcCtx.Redis.Hset("wsServerUri", strconv.FormatInt(req.UserId, 10), wsServerUri)
	return wsServerUri, nil
}
