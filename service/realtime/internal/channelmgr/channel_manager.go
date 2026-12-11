package channelmgr

import (
	"sync"

	"github.com/gorilla/websocket"
)

type ChannelManager struct {
	mu          sync.RWMutex
	userConnMap map[string]*websocket.Conn // 正向映射：userId → WebSocket 连接
	connUserMap map[*websocket.Conn]string // 反向映射：WebSocket 连接 → userId
}

// 全局单例实例
var manager = &ChannelManager{
	userConnMap: make(map[string]*websocket.Conn),
	connUserMap: make(map[*websocket.Conn]string),
}

// 返回全局唯一的 ChannelManager 实例
func GetManager() *ChannelManager {
	return manager
}

// 用户上线：绑定 userId 与 WebSocket 连接
func (cm *ChannelManager) AddUserConn(userId string, conn *websocket.Conn) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	// 踢掉旧连接
	if oldConn, ok := cm.userConnMap[userId]; ok {
		delete(cm.connUserMap, oldConn)
		oldConn.Close()
	}
	// 写入新的双向映射
	cm.userConnMap[userId] = conn
	cm.connUserMap[conn] = userId
}

// 根据 userId 查找该用户的 WebSocket 连接
func (cm *ChannelManager) GetConnByUserId(userId string) *websocket.Conn {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.userConnMap[userId]
}

// WebSocket 连接反查 userId
func (cm *ChannelManager) GetUserIdByConn(conn *websocket.Conn) string {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.connUserMap[conn]
}

// 用户下线：根据连接移除双向映射
func (cm *ChannelManager) RemoveByConn(conn *websocket.Conn) string {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	userId, ok := cm.connUserMap[conn]
	if ok {
		delete(cm.connUserMap, conn)
		delete(cm.userConnMap, userId)
	}
	return userId
}

// 根据 userId 移除双向映射（主动踢人场景使用）
func (cm *ChannelManager) RemoveByUserId(userId string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	conn, ok := cm.userConnMap[userId]
	if ok {
		delete(cm.userConnMap, userId)
		delete(cm.connUserMap, conn)
	}
}

// 返回当前节点的在线用户数（用于健康检查接口展示）
func (cm *ChannelManager) OnlineCount() int {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return len(cm.userConnMap)
}
