// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package svc

import (
	"context"
	"fmt"

	"infinitechatgo/common/common"
	"infinitechatgo/common/model/constants"

	"infinitechatgo/service/realtime/internal/channelmgr"
	"infinitechatgo/service/realtime/internal/config"
	"infinitechatgo/service/user/rpc/userrpc"

	"github.com/zeromicro/go-queue/kq"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
	clientv3 "go.etcd.io/etcd/client/v3"
)

type ServiceContext struct {
	Config config.Config
	// Redis 客户端
	Redis *redis.Redis

	// WebSocket 连接管理器(全局单例)
	ChannelManager *channelmgr.ChannelManager

	// Kafka 生产者 store-topic
	// 用途：将用户发的消息发送到 "store-topic"，由 OfflineDataService 消费并存入 MySQL
	StorePusher *kq.Pusher

	// Kafka 生产者 - message-topic
	// 用途：将用户发的消息发送到 "message-topic"，由Consumer 消费并推送给在线用户
	// 使用 sessionId 作为 key 保证同一会话的消息有序
	MessagePusher *kq.Pusher

	// Kafka 生产者 - store-notification-topic
	// 用途：当系统通知的接收者离线时，将通知转发到此 topic 进行持久化
	// 用户下次上线时，客户端会拉取离线通知
	NotificationStorePusher *kq.Pusher

	// Etcd 客户端
	EtcdClient *clientv3.Client

	// User RPC 客户端
	UserRpc userrpc.UserRpc
}

func NewServiceContext(c config.Config) *ServiceContext {
	// ============ 1. Redis ============
	rds := redis.MustNewRedis(c.Redis)

	// ============ 2. Kafka 生产者 ============
	// 创建三个 Pusher，分别对应三个 topic：
	//   store-topic: 消息持久化（写入 MySQL）
	//   message-topic: 消息推送（发给在线用户）
	//   store-notification-topic: 离线通知持久化（用户离线时转发通知到这里）
	var storePusher, messagePusher, notificationStorePusher *kq.Pusher
	if len(c.Kafka.Brokers) > 0 {
		storePusher = kq.NewPusher(c.Kafka.Brokers, constants.KafkaMessageTopicStore)
		messagePusher = kq.NewPusher(c.Kafka.Brokers, constants.KafkaMessageTopicPush)
		notificationStorePusher = kq.NewPusher(c.Kafka.Brokers, constants.KafkaStoreNotificationTopic)
		common.Info("Kafka Pushers 初始化完成")
	} else {
		common.Warn("Kafka Brokers 未配置，消息将无法持久化和推送")
	}

	// ============ 3. Etcd 服务注册 ============
	var etcdClient *clientv3.Client
	if len(c.Etcd.Endpoints) > 0 {
		cli, err := clientv3.New(clientv3.Config{Endpoints: c.Etcd.Endpoints})
		if err != nil {
			common.Errorf("Etcd 连接失败: %s", err.Error())
		} else {
			etcdClient = cli
			registerService(cli, c)
		}
	}

	// ============ User RPC 客户端 ============
	// go-zero 从 etcd 自动发现 user.rpc 地址，支持负载均衡
	userRpc := userrpc.NewUserRpc(zrpc.MustNewClient(c.UserRpc))
	common.Info("User RPC 客户端初始化成功......")

	return &ServiceContext{
		Config:                  c,
		Redis:                   rds,
		ChannelManager:          channelmgr.GetManager(),
		StorePusher:             storePusher,
		MessagePusher:           messagePusher,
		NotificationStorePusher: notificationStorePusher,
		EtcdClient:              etcdClient,
		UserRpc:                 userRpc,
	}
}

func registerService(cli *clientv3.Client, c config.Config) {
	// 拼接节点地址
	addr := fmt.Sprintf("%s:%d", c.Etcd.PublicIP, c.WebSocket.Port)
	// 拼接 etcd key
	key := fmt.Sprintf("%s/%s", c.Etcd.Prefix, addr)

	// 创建租约：30 秒 TTL，到期自动删除（除非续约）
	lease, err := cli.Grant(context.Background(), 30)
	if err != nil {
		common.Errorf("Etcd 创建租约失败：%s", err.Error())
		return
	}

	// 写入 etcd, 绑定租约
	_, err = cli.Put(context.Background(), key, addr, clientv3.WithLease(lease.ID))
	if err != nil {
		common.Errorf("Etcd 注册服务失败：%s", err.Error())
		return
	}

	// // 开启自动续约：go-zero 的 etcd client 会在后台定期发送续约请求
	ch, err := cli.KeepAlive(context.Background(), lease.ID)
	if err != nil {
		common.Errorf("Etcd KeepAlive 失败：%s", err.Error())
		return
	}

	// 必须消费 KeepAlive 返回的 channel, 否则会阻塞导致续约的停止
	go func() {
		for range ch {
			// 续约成功，静默处理（不打日志，避免每 10 秒刷一行）
		}
		// channel 关闭
		common.Warn("Etcd KeepAlive channel 关闭，服务注册可能已经失效")
	}()

	common.Infof("Etcd 服务注册成功: key=%s, value=%s", key, addr)

}
