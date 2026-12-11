package websocket

import (
	"context"
	"encoding/json"
	"fmt"
	"infinitechatgo/service/user/rpc/user"
	"strconv"
	"time"

	"net/http"

	"infinitechatgo/common/common"
	"infinitechatgo/common/model/constants"
	"infinitechatgo/common/model/dto"
	"infinitechatgo/common/utils"

	"infinitechatgo/service/realtime/internal/channelmgr"
	rtc "infinitechatgo/service/realtime/internal/constants"
	"infinitechatgo/service/realtime/internal/svc"

	ws "github.com/gorilla/websocket"
)

// ws相关常量
const (
	// readTimeout 读超时时间
	// 如果 60 秒内没收到客户端任何消息（包括心跳 ping），判定连接超时并断开
	readTimeout = 60 * time.Second

	// writeTimeout 写超时时间
	// 向客户端发送消息时，如果 10 秒内没发完就判定写超时
	writeTimeout = 10 * time.Second

	// maxMessageSize 单条消息最大字节数 (64KB)
	// 超过此大小的消息会被 gorilla/websocket 自动拒绝
	maxMessageSize = 65536
)

// 升级器，用于将 HTTP 连接升级为 WebSocket 连接
var upgrader = ws.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// CheckOrigin 控制是否允许跨域的 WebSocket 连接
	// 生产环境应改为白名单校验，只允许自己的前端域名
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

/*
 * 启动 WebSocket 服务器
 */
func StartWebSocketServer(svcCtx *svc.ServiceContext) {
	// 确定 WebSocket 路径， 默认 /ws/chat
	wsPath := svcCtx.Config.WebSocket.Path
	if wsPath == "" {
		wsPath = constants.WsServiceUri
	}

	mux := http.NewServeMux()
	mux.HandleFunc(wsPath, func(w http.ResponseWriter, r *http.Request) {
		handleWebSocket(w, r, svcCtx)
	})

}

// 处理单个 WebSocket 连接的完整生命周期

func handleWebSocket(w http.ResponseWriter, r *http.Request, svcCtx *svc.ServiceContext) {
	// ========== 1. 认证 ==========
	// 当前简化实现：直接从 Header 取 UserId，不做 JWT 校验
	// 后续可以在这里加 JWT 校验逻辑
	userId := r.Header.Get("UserId")
	if userId == "" {
		userId = r.URL.Query().Get("UserId")
		if userId == "" {
			userId = r.URL.Query().Get("userId")
		}
	}
	if userId == "" {
		http.Error(w, "缺少 UserId", http.StatusBadRequest)
		return
	}

	// ========== 2. HTTP → WebSocket 升级 ==========
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		common.Errorf("WebSocket 升级失败，userId = %s, err = %s", userId, err.Error())
		return
	}

	common.Infof("WebSocket 连接建立：userId = %s, remoteAddr = ")

	// ========== 3. 绑定到 ChannelManager ==========
	svcCtx.ChannelManager.AddUserConn(userId, conn)

	// ========== 4. Redis 注册在线状态 ==========
	// 在 Redis Hash "wsServerUri" 中写入: userId → "ip:port"
	// 其他服务可以通过 HGET wsServerUri {userId} 知道该用户连在哪个 WS 节点上
	wsAddr := fmt.Sprintf("%s:%v", svcCtx.Config.Etcd.PublicIP, svcCtx.Config.WebSocket.Port)
	if err := svcCtx.Redis.Hset(rtc.RedisWsServerUri, userId, wsAddr); err != nil {
		common.Errorf("Redis 写入在线状态失败, userId=%s, err=%s", userId, err.Error())
	}

	// ========== 5. 注册清理函数 ==========
	// defer 确保无论因为什么原因退出循环（正常关闭、异常断开、超时），都会执行清理
	defer clearConnection(conn, svcCtx)

	// ========== 6. 配置连接参数 ==========
	// 设置最大消息大小限制 64KB 65536b
	conn.SetReadLimit(maxMessageSize)
	// 设置首次读超时
	conn.SetReadDeadline(time.Now().Add(readTimeout))
	// 收到 WebSocket 协议层的 Pong 帧时，重置读超时
	// （注意：这是 WebSocket 协议层的 Pong，不是我们应用层的 "pong" 文本）
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		return nil
	})

	// ========== 7. 消息读取循环 ==========
	for {
		// ReadMessage 会阻塞直到收到消息或超时
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			// 区别正常关闭和异常断开
			if ws.IsUnexpectedCloseError(err, ws.CloseGoingAway, ws.CloseNormalClosure) {
				common.Warnf("WebSocket 异常断开: userId=%s, err=%s", userId, err.Error())
			} else {
				common.Infof("WebSocket 连接正常关闭: userId=%s", userId)
			}
			break
		}

		// 每次收到消息都重置读超时（证明连接还活着）
		conn.SetReadDeadline(time.Now().Add(readTimeout))

		msgText := string(msgBytes)

		// --- 心跳处理 ---
		// 客户端定期发 "ping" 文本，服务端返回 "pong" 文本
		if msgText == rtc.HeartbeatPing {
			conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if err := conn.WriteMessage(ws.TextMessage, []byte(rtc.HeartbeatPong)); err != nil {
				common.Errorf("心跳 pong 发送失败: userId=%s, err=%s", userId, err.Error())
				break
			}

			// --- 业务消息处理 ---
			handleBusinessMessage(conn, msgText, svcCtx)

		}
	}
}

/*
 * 详细流程：
 *   1. 将客户端发来的 JSON 字符串解析为 MessageRequest 结构体
 *   2. 服务端补充 MessageId（雪花ID，全局唯一）和 CreatedTime（服务端时间）
 *   3. 基本参数校验：单聊必须有 receiverId，群聊不能有 receiverId
 *   4. 消息序列化后发到两个 Kafka topic：
 *      - store-topic：OfflineDataService 消费，将消息存入 MySQL（持久化）
 *      - message-topic：本服务的 Consumer 消费，推送给在线用户（实时推送）
 *
 * 为什么要发两个 topic？
 *   持久化和推送是两个独立的关注点，解耦后可以独立扩展和容错。
 *   比如推送失败不影响持久化，持久化服务宕机不影响实时推送。
 */

// 处理业务消息：解析 -> 补充字段 -> 校验 -> 发送到 kafka
func handleBusinessMessage(conn *ws.Conn, msgText string, svcCtx *svc.ServiceContext) {
	// 1. JSON -> MessageRequest
	var msgReq dto.MessageRequest
	if err := json.Unmarshal([]byte(msgText), &msgReq); err != nil {
		common.Errorf("消息解析失败: err=%s", err.Error())
		sendErrorToClient(conn, "", rtc.ErrorCodeParamsError, "消息格式错误")
		return
	}
	// 日志记录收到消息
	common.Infof("收到消息: senderId=%d, sessionId=%d, sessionType=%d, content=%s",
		msgReq.SenderId, msgReq.SessionId, msgReq.SessionType, msgText)

	// 2. 服务端补充字段
	msgReq.MessageId = utils.NextId()
	now := time.Now()
	msgReq.CreatedTime = &now

	// 3. 基本参数校验
	if errCode, errMsg := checkMessage(msgReq.SessionType, msgReq.ReceiverId); errCode != 0 {
		common.Warnf("消息参数校验失败: errorCode=%d, clientMessageId=%s", errCode, msgReq.ClientMessageId)
		sendErrorToClient(conn, msgReq.ClientMessageId, errCode, errMsg)
		return
	}

	// ============ 4. 消息发送权限校验============
	if validateResult := validateMessage(svcCtx, &msgReq); validateResult != nil && !validateResult.Allowed {
		errMsg := rtc.ValidationErrorMessages[int(validateResult.ErrorCode)]
		if errMsg == "" {
			errMsg = validateResult.RejectReason
		}
		common.Warnf("消息发送被拒绝: senderId=%d, sessionId=%d, errorCode=%d, reason=%s", msgReq.SenderId, msgReq.SessionId, validateResult.ErrorCode, validateResult.RejectReason)
		sendErrorToClient(conn, msgReq.ClientMessageId, int(validateResult.ErrorCode), errMsg)
		return
	}
	// ============ 校验结束 ============

	// 5. 序列化发 Kafka
	msgJSON, err := json.Marshal(msgReq)
	if err != nil {
		common.Errorf("消息序列化失败: %s", err.Error())
		sendErrorToClient(conn, msgReq.ClientMessageId, rtc.ErrorCodeParamsError, "系统错误，请稍后重试")
		return
	}
	msgStr := string(msgJSON)
	if svcCtx.StorePusher != nil {
		if err := svcCtx.StorePusher.Push(context.Background(), msgStr); err != nil {
			common.Errorf("Kafka store-topic 发送失败: messageId=%d, err=%s", msgReq.MessageId, err.Error())
		}
	}

	if svcCtx.MessagePusher != nil {
		sessionKey := strconv.FormatInt(msgReq.SessionId, 10)
		if err := svcCtx.MessagePusher.KPush(context.Background(), sessionKey, msgStr); err != nil {
			common.Errorf("Kafka message-topic 发送失败: messageId=%d, err=%s", msgReq.MessageId, err.Error())
		}
	}
}

/*
 *  消息发送权限校验
 *
 *   - 单聊：校验用户状态 + 好友关系 + 是否被拉黑
 *   - 群聊：校验用户状态 + 群成员资格
 *   - 机器人：跳过校验
 *
 * 严格模式：RPC 调用失败时拒绝发送（宁可误拦不可漏过）
 */
func validateMessage(svcCtx *svc.ServiceContext, msgReq *dto.MessageRequest) *validateResult {
	// 如果 UserRpc 未初始化，拒绝消息发送
	if svcCtx.UserRpc == nil {
		common.Warn("UserRpc 未初始化，拒绝消息发送")
		return &validateResult{Allowed: false, RejectReason: "SERVICE_UNAVAILABLE", ErrorCode: int32(rtc.ErrorCodeServiceUnavail)}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	switch msgReq.SessionType {
	case rtc.SessionTypeSignal:
		// 单聊信息
		if msgReq.ReceiverId == nil {
			return nil // 已在 checkMessage 中校验
		}
		resp, err := svcCtx.UserRpc.ValidateSingleMessage(ctx, &user.ValidateSingleMessageReq{
			SenderId:   msgReq.SenderId,
			ReceiverId: *msgReq.ReceiverId,
			SessionId:  msgReq.SessionId,
		})
		if err != nil {
			common.Errorf("消息校验 RPC 调用失败: err=%s", err.Error())
			return &validateResult{Allowed: false, RejectReason: "SERVICE_UNAVAILABLE", ErrorCode: int32(rtc.ErrorCodeServiceUnavail)}
		}
		return &validateResult{Allowed: resp.Allowed, RejectReason: resp.RejectReason, ErrorCode: resp.ErrorCode}

	case rtc.SessionTypeGroup:
		// 群聊信息
		resp, err := svcCtx.UserRpc.ValidateGroupMessage(ctx, &user.ValidateGroupMessageReq{
			SenderId:  msgReq.SenderId,
			SessionId: msgReq.SessionId,
		})
		if err != nil {
			common.Errorf("群聊消息校验 RPC 调用失败: err=%s", err.Error())
			return &validateResult{Allowed: false, RejectReason: "SERVICE_UNAVAILABLE", ErrorCode: int32(rtc.ErrorCodeServiceUnavail)}
		}
		return &validateResult{Allowed: resp.Allowed, RejectReason: resp.RejectReason, ErrorCode: resp.ErrorCode}

	case rtc.SessionTypeRobot:
		// 机器人消息不校验
		return nil
	}
	return nil
}

// validateResult 校验结果
type validateResult struct {
	Allowed      bool
	RejectReason string
	ErrorCode    int32
}

/*
 *  校验消息的基本参数是否合法
 *
 * 校验规则：
 *   - 单聊（sessionType=0）：必须指定 receiverId（发给谁）
 *   - 群聊（sessionType=1）：不能指定 receiverId（群聊是广播给所有成员的）
 *
 * 返回值：
 *   errorCode=0 表示校验通过
 *   errorCode>0 表示校验失败，附带错误描述
 */
func checkMessage(sessionType int, receiverId *int64) (int, string) {
	if sessionType == rtc.SessionTypeSignal && receiverId == nil {
		return rtc.ErrorCodeSignalType, "单聊消息必须指定接收者"
	}
	if sessionType == rtc.SessionTypeGroup && receiverId != nil {
		return rtc.ErrorCodeGroupType, "群聊消息不需要指定接收者"
	}
	return 0, ""
}

// 通过 WebSocket 向客户端发送错误响应
func sendErrorToClient(conn *ws.Conn, clienetMessageId string, errorCode int, errorMessage string) {
	resp := dto.MessageErrorResponse{
		Type:            rtc.MessageTypeError,
		ErrorCode:       errorCode,
		ErrorMessage:    errorMessage,
		ClientMessageId: clienetMessageId,
		Timestamp:       time.Now().UnixMilli(),
	}
	respJSON, _ := json.Marshal(resp)

	conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	conn.WriteMessage(ws.TextMessage, respJSON)
}

/*
 * 客户端收到 type="ERROR" 的消息后，应根据 errorCode 展示对应的错误提示
 * 并可通过 clientMessageId 关联到是哪条消息发送失败了
 */

/*
 * 清理步骤：
 *   1. 从 ChannelManager 移除 userId ↔ conn 的双向映射
 *   2. 从 Redis Hash "wsServerUri" 中删除该用户的在线记录
 *   3. 关闭 WebSocket 连接（释放底层 TCP 资源）
 *
 * 这个函数通过 defer 调用，保证无论连接因为什么原因断开都会执行
 */

// 连接断开后的清理工作
func clearConnection(conn *ws.Conn, svcCtx *svc.ServiceContext) {
	// 从 ChannelManager 移除
	userId := svcCtx.ChannelManager.RemoveByConn(conn)
	if userId != "" {
		// 从 Redis 中删除在线状态
		if _, err := svcCtx.Redis.Hdel(rtc.RedisWsServerUri, userId); err != nil {
			common.Errorf("Redis 移除在线状态失败，userId=%s, err=%s", userId, err.Error())
		}
		common.Infof("连接已清理: userId=%s", userId)
	}
	conn.Close()
}

/*
 * 向指定在线用户推送消息（供 Kafka Consumer 调用）
 *
 * 参数：
 *   cm      - ChannelManager 实例，用于查找用户的 WebSocket 连接
 *   userId  - 目标用户ID（字符串形式）
 *   message - 要推送的消息 JSON 字节（已序列化好的 MessageResponse）
 *
 * 返回值：
 *   true  - 用户在线且消息发送成功
 *   false - 用户不在线（连接不在当前节点上）或发送失败
 *
 * 注意：如果返回 false 且用户确实离线，Consumer 应考虑将消息存入离线存储
 */
func SendMessageToUser(cm *channelmgr.ChannelManager, userId string, message []byte) bool {
	conn := cm.GetConnByUserId(userId)
	if conn == nil {
		return false
	}
	conn.SetWriteDeadline(time.Now().Add(writeTimeout))
	if err := conn.WriteMessage(ws.TextMessage, message); err != nil {
		common.Errorf("消息推送失败: userId=%s, err=%s", userId, err.Error())
		return false
	}
	return true
}
