// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package offlinedata

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"infinitechatgo/common/common"

	"infinitechatgo/service/offline/api/internal/svc"
	"infinitechatgo/service/offline/api/internal/types"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
)

type OfflineDataLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewOfflineDataLogic(ctx context.Context, svcCtx *svc.ServiceContext) *OfflineDataLogic {
	return &OfflineDataLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

const GetAndDeleteOfflineDataLua = `
    local sessionKey = KEYS[1]
    local countKey = KEYS[2]

    -- 获取两个 hash 的所有字段 (返回格式为 [k1, v1, k2, v2...])
    local sessionData = redis.call('HGETALL', sessionKey)
    local countData = redis.call('HGETALL', countKey)

    -- 删除两个 key
    redis.call('DEL', sessionKey, countKey)

    -- 返回嵌套数组 {{k,v,k,v}, {k,v,k,v}}
    return {sessionData, countData}
`

func (l *OfflineDataLogic) OfflineData(req *types.OfflineDataReq) (resp []types.OfflineDataResponse, err error) {
	// 从 redis 读取 某个用户的 离线会话快照和未读数快照
	sessionSnapshotKey := fmt.Sprintf("user:%d", req.UserId)
	sessionCountKey := fmt.Sprintf("user:%d:count", req.UserId)

	script := redis.NewScript(GetAndDeleteOfflineDataLua)
	val, err := l.svcCtx.Redis.ScriptRunCtx(l.ctx, script, []string{sessionSnapshotKey, sessionCountKey})
	// 检查读取错误
	if err != nil {
		common.Error("执行Lua脚本失败：%s", err.Error())
		return []types.OfflineDataResponse{}, err
	}

	// 检查返回值是否为空
	if val == nil {
		return []types.OfflineDataResponse{}, nil
	}

	outerList, ok := val.([]interface{})
	if !ok || len(outerList) < 2 {
		return []types.OfflineDataResponse{}, nil
	}

	// outerList[0] 是 sessionData, outerList[1] 是 countData。将切片转为map
	sessionMap := flatListToMap(outerList[0].([]interface{})) // ["1001", "{\"lastMsgContent\":\"你好\"}", "1002", "{\"lastMsgContent\":\"再见\"}"]
	countMap := flatListToMap(outerList[1].([]interface{}))   // ["1002", "5", "1001", "3"]

	var responses []types.OfflineDataResponse

	// 4. 组装数据
	for sessionId, jsonStr := range sessionMap {
		var data map[string]string
		// 解析 JSON 字符串为 map[string]string
		if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
			continue // 容错处理
		}

		// 获取未读数，默认 "0"
		unreadCount := "0"
		if c, exists := countMap[sessionId]; exists {
			unreadCount = c
		}

		// 类型安全转换
		sId, _ := strconv.ParseInt(sessionId, 10, 64)
		uType, _ := strconv.Atoi(data["type"])
		sType, _ := strconv.Atoi(data["sessionType"])
		cnt, _ := strconv.Atoi(unreadCount)
		senderId, _ := strconv.ParseInt(data["senderId"], 10, 64)

		responses = append(responses, types.OfflineDataResponse{
			Type:           int32(uType),
			SessionType:    int32(sType),
			SessionId:      sId,
			SenderId:       senderId,
			Avatar:         data["avatar"],
			Name:           data["name"],
			LastMsgContent: data["lastMsgContent"],
			LastMsgTime:    data["lastMsgTime"],
			Count:          int32(cnt),
		})
	}

	return responses, nil
}

// 将 [k1, v1, k2, v2] 转换为 map
func flatListToMap(list []interface{}) map[string]string {
	res := make(map[string]string)
	for i := 0; i < len(list); i++ {
		if i+1 < len(list) {
			key, _ := list[i].(string)
			value, _ := list[i+1].(string)
			if key != "" {
				res[key] = value
			}
		}
	}
	return res
}
