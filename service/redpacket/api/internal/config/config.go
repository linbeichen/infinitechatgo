// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package config

import (
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	rest.RestConf
	DataSource  string
	Cache       cache.CacheConf
	Redis       redis.RedisConf
	Kafka       KafkaConf
	UserRpc     zrpc.RpcClientConf
	ServiceConf service.ServiceConf `json:",optional"`
}

type KafkaConf struct {
	Brokers []string
}
