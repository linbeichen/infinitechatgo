// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package main

import (
	"flag"
	"fmt"

	"infinitechatgo/common/common"
	"infinitechatgo/common/model/constants"
	"infinitechatgo/service/realtime/internal/config"
	"infinitechatgo/service/realtime/internal/consumer"
	"infinitechatgo/service/realtime/internal/svc"
	ws "infinitechatgo/service/realtime/internal/websocket"

	"github.com/zeromicro/go-queue/kq"
	"github.com/zeromicro/go-zero/core/conf"
	"github.com/zeromicro/go-zero/rest"
)

var configFile = flag.String("f", "etc/realtime-api.yaml", "the config file")

/*
 * RealTimeService 服务主入口
 *
 * 启动四个组件:
 *   1. REST API 服务（端口 8102） -- 健康检查
 *   2. WebSocket 服务（端口 9101） -- 客户端 长连接
 *   3. Message Consumer -- 消费 message-topic，推送消息给在线用户
 *   4. Notification Consumer -- 消费 system-notification-topic, 推送系统通知
 */
func main() {
	flag.Parse()

	var c config.Config
	conf.MustLoad(*configFile, &c)

	svcCtx := svc.NewServiceContext(c)

	// ========== 1. REST API 服务（端口 8102）==========
	server := rest.MustNewServer(c.RestConf)
	defer server.Stop()

	// ========== 2. WebSocket 服务（端口 9101）==========
	go ws.StartWebSocketServer(svcCtx)

	// ========== 3. 启动 Kafka Consumers ==========
	if len(c.Kafka.Brokers) > 0 {
		// 3a. Message Consumer
		// 消费 message-topic，将聊天消息推送给在线用户
		go startMessageConsumer(c, svcCtx)

		// 3b. Notification Consumer
		// 消费 system-notification-topic，将系统通知推送给在线用户
		go startNotificationConsumer(c, svcCtx)
	} else {
		common.Warn("Kafka 未配置，消息推送和系统通知功能不可用")
	}

	// 打印启动信息
	fmt.Printf("RealTimeService 启动完成\n")
	fmt.Printf("  REST API:       %s:%d/health\n", c.Host, c.Port)
	fmt.Printf("  WebSocket:      %s:%d%s\n", c.Host, c.WebSocket.Port, c.WebSocket.Path)
	fmt.Printf("  Kafka Consumer: message-topic (%s)\n", c.Kafka.MessageConsumerGroup)
	fmt.Printf("  Kafka Consumer: system-notification-topic (%s)\n", c.Kafka.NotificationConsumerGroup)

	// 启动 REST 服务（阻塞，直到进程退出）
	server.Start()
}

/*
 * 启动消息推送消费者
 *
 * 使用 go-queue 的 kq.MustNewQueue 创建 Kafka 消费者
 * 消费 message-topic，由 MessageConsumer 处理每条消息
 *
 * kq.KqConf 字段说明：
 *   Brokers:    Kafka 集群地址
 *   Group:      消费者组名（同组内多个实例互相竞争消费，保证一条消息只被一个实例处理）
 *   Topic:      消费的 topic 名
 *   Offset:     新消费者组首次启动时从哪里开始消费（first=最早, last=最新）
 *   Consumers:  消费者并发数
 *   Processors: 消息处理并发数
 */
func startMessageConsumer(c config.Config, svcCtx *svc.ServiceContext) {
	msgConsumer := consumer.NewMessageConsumer(svcCtx)

	q := kq.MustNewQueue(kq.KqConf{
		Brokers:    c.Kafka.Brokers,
		Group:      c.Kafka.MessageConsumerGroup,
		Topic:      constants.KafkaMessageTopicPush, // "message-topic"
		Offset:     "last",                          // 只消费启动后的新消息
		Consumers:  4,
		Processors: 4,
	}, msgConsumer)

	defer q.Stop()
	common.Infof("Message Consumer 启动: topic=%s, group=%s", constants.KafkaMessageTopicPush, c.Kafka.MessageConsumerGroup)
	q.Start() // 阻塞
}

/*
 * 启动系统通知消费者
 *
 * 消费 system-notification-topic，由 NotificationConsumer 处理每条通知
 */
func startNotificationConsumer(c config.Config, svcCtx *svc.ServiceContext) {
	notifConsumer := consumer.NewNotificationConsumer(svcCtx)

	q := kq.MustNewQueue(kq.KqConf{
		Brokers:    c.Kafka.Brokers,
		Group:      c.Kafka.NotificationConsumerGroup,
		Topic:      constants.KafkaSystemNotificationTopic, // "system-notification-topic"
		Offset:     "last",
		Consumers:  3,
		Processors: 3,
	}, notifConsumer)

	defer q.Stop()
	common.Infof("Notification Consumer 启动: topic=%s, group=%s", constants.KafkaSystemNotificationTopic, c.Kafka.NotificationConsumerGroup)
	q.Start() // 阻塞
}
