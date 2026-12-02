// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package user

import (
	"context"
	"fmt"

	"infinitechatgo/common/common"
	commonDto "infinitechatgo/common/model/dto"
	"infinitechatgo/service/user/api/internal/svc"
	"infinitechatgo/service/user/api/internal/types"
	"infinitechatgo/service/user/api/internal/types/dto"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
)

type GetBalanceDetailLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetBalanceDetailLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetBalanceDetailLogic {
	return &GetBalanceDetailLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetBalanceDetailLogic) GetBalanceDetail(req *types.GetBalanceDetailRequest) (*commonDto.PageResponse[dto.BalanceLogDTO], error) {
	// 参数校验
	common.ThrowIfWithMsg(req.UserId <= 0, common.ParamsError, "用户ID不能为空")

	pageNum := int(req.PageNum)
	pageSize := int(req.PageSize)

	// 查询总数
	total, err := l.svcCtx.BalanceLogModel.CountByUserId(l.ctx, req.UserId)
	if err != nil {
		return nil, err
	}

	// 空数据直接返回
	if total == 0 {
		return commonDto.NewPageResponse([]dto.BalanceLogDTO{}, total, pageNum, pageSize), nil
	}

	// 查询用户昵称
	userName := ""
	userInfo, err := l.svcCtx.UserModel.FindOne(l.ctx, req.UserId)

	if err == nil && userInfo != nil {
		userName = userInfo.Nickname
	}

	// 分页查询余额日志
	logs, err := l.svcCtx.BalanceLogModel.FindPageByUserId(l.ctx, req.UserId, pageNum, pageSize)
	if err != nil {
		common.Errorf("查询用户余额明细失败，用户ID：%d，错误信息：%s", req.UserId, err.Error())
		return nil, common.SystemError
	}

	list := make([]dto.BalanceLogDTO, 0, len(logs))
	// 把查询结果 logs 的数据转换为 dto.BalanceLogDTO 类型
	for _, log := range logs {
		item := dto.BalanceLogDTO{
			UserName: userName,
			Type:     int32(log.Type),
			// 金融从分转换成元，保留2位小数
			Amount: decimal.NewFromInt(log.Amount).Div(decimal.NewFromInt(100)).Round(2),
			Time:   fmt.Sprintf("%02d月%02d日 %02d:%02d", log.CreatedTime.Month(), log.CreatedTime.Day(), log.CreatedTime.Hour(), log.CreatedTime.Minute()),
		}
		list = append(list, item)
	}

	return commonDto.NewPageResponse(list, total, pageNum, pageSize), nil
}
