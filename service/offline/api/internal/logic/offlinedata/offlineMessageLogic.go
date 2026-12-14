// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package offlinedata

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"infinitechatgo/common/model/constants"
	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"
	"infinitechatgo/service/user/rpc/user"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type OfflineMessageLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewOfflineMessageLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OfflineMessageLogic {
	return &OfflineMessageLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// 根据sessionId 和 未读数 获取离线消息
func (l *OfflineMessageLogic) OfflineMessage(req *types.OfflineMessageRequest) (resp []types.OfflineHistoryMessageResponse, err error) {
	if req.SessionId <= 0 || req.UnreadOfflineCount <= 0 {
		return []types.OfflineHistoryMessageResponse{}, nil
	}

	result := []types.OfflineHistoryMessageResponse{}

	redisMessages := GetOfflineMessagesFromRedis(l.svcCtx.Redis, req.SessionId, req.UnreadOfflineCount)
	if len(redisMessages) > 0 {
		result = append(result, redisMessages...)
	}

	hotBoundary := time.Now().UnixMilli() - constants.SevenDaysMillis
	if len(result) < int(req.UnreadOfflineCount) {
		remaining := int(req.UnreadOfflineCount) - len(result)
		mysqlMessages := GetOfflineOrHistoryMessagesFromMysql(l.svcCtx, l.ctx, req.SessionId, hotBoundary, remaining)
		result = append(result, mysqlMessages...)
	}

	return result, nil
}

// 从 Redis 拉取离线消息
func GetOfflineMessagesFromRedis(redis *redis.Redis, sessionId int64, unreadOfflineCount int32) []types.OfflineHistoryMessageResponse {
	sessionMessagesKey := fmt.Sprintf("session:%d", sessionId)
	// 从 Redis 中获取离线消息 JSON 字符串
	// Zrevrange(key string, start int64, stop int64) ([]string, error) 通过 key 起始排名 start 和末尾排名 stop 从 ZSet 中获取元素
	messageJsonSet, err := redis.Zrevrange(sessionMessagesKey, 0, int64(unreadOfflineCount-1))
	if err != nil {
		return []types.OfflineHistoryMessageResponse{}
	}

	return GetHistoryOrOfflineMessagesFromRedis(messageJsonSet)
}

// 从 MySQL 查询离线或者历史消息记录
func GetOfflineOrHistoryMessagesFromMysql(svcCtx *svc.ServiceContext, ctx context.Context, sessionId int64, hotBoundary int64, remaining int) []types.OfflineHistoryMessageResponse {
	// 当前时间戳
	beforeTime := time.UnixMilli(hotBoundary)
	// 获取指定会话当前的消息记录
	messages, err := svcCtx.MessageModel.FindBySessionBeforeTime(ctx, sessionId, beforeTime, remaining)
	if err != nil || len(messages) == 0 {
		return []types.OfflineHistoryMessageResponse{}
	}

	// 收集所有 senderId（去重）
	senderIds := make([]int64, 0)
	seen := make(map[int64]bool)
	for _, m := range messages {
		if !seen[m.SenderId] {
			seen[m.SenderId] = true
			senderIds = append(senderIds, m.SenderId)
		}
	}

	// 批量获取用户信息
	// 通过 rpc 获取用户信息
	userInfoMap := make(map[int64]*user.BatchUserInfoItem)
	if len(senderIds) > 0 {
		batchResp, err := svcCtx.UserRpc.BatchGetUserInfos(ctx, &user.BatchGetUserInfosReq{UserIds: senderIds})
		if err != nil {
			logx.Errorf("批量获取用户信息失败: %s", err.Error())
			// 批量查询失败了，降级为逐个查询
			for _, uid := range senderIds {
				// 通过 rpc 查询单个用户信息
				resp, err := svcCtx.UserRpc.GetUserInfo(ctx, &user.UserIdReq{UserId: uid})
				if err == nil {
					userInfoMap[uid] = &user.BatchUserInfoItem{
						UserId:   resp.UserId,
						Nickname: resp.Nickname,
						Avatar:   resp.Avatar,
					}
				}
			}
		} else {
			for _, u := range batchResp.Users {
				userInfoMap[u.UserId] = u
			}
		}
	}

	result := make([]types.OfflineHistoryMessageResponse, 0, len(messages))
	// 把 消息 从数据库查询结果格式 Message 转换成 响应结构体格式 OfflineHistoryMessageResponse
	for _, m := range messages {
		// 当前北京时间
		loc, _ := time.LoadLocation("Asia/Shanghai")
		createdTime := m.CreatedTime.In(loc).Format("2006-01-02 15:04:05")

		// 响应里消息体结构体格式 MessageBody
		var body types.MessageBody
		// 消息内容
		if m.Type == 3 { // 红包消息
			_ = json.Unmarshal([]byte(m.Content), &body)
		} else {
			body.Content = m.Content
			if m.ReplyId.Valid {
				body.ReplyId = m.ReplyId.Int64
			}
		}

		avatar := ""
		name := ""
		if info, ok := userInfoMap[m.SenderId]; ok {
			avatar = info.Avatar
			name = info.Nickname
		}

		result = append(result, types.OfflineHistoryMessageResponse{
			Type:        int32(m.Type),
			SenderId:    m.SenderId,
			Avatar:      avatar,
			Name:        name,
			CreatedTime: createdTime,
			Body:        body,
		})
	}

	return result
}

// 把从 Redis 拉取离线或历史消息记录的 Json 字符串 转成响应结构体 OfflineHistoryMessageResponse
func GetHistoryOrOfflineMessagesFromRedis(messageJsonSet []string) []types.OfflineHistoryMessageResponse {
	// Redis 没有离线历史消息
	if len(messageJsonSet) < 1 {
		return []types.OfflineHistoryMessageResponse{}
	}

	result := []types.OfflineHistoryMessageResponse{}
	for _, val := range messageJsonSet {
		// 定义 结构体接收 JSON 字符串解码结果
		addRes := types.OfflineHistoryMessageResponse{}
		err := json.Unmarshal([]byte(val), &addRes)
		if err == nil {
			result = append(result, addRes)
		}
	}
	return result
}
