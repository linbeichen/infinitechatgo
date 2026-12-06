package config

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"
)

type Config struct {
	zrpc.RpcServerConf

	// MySQl 连接字符串
	DataSource string

	// Redis 配置
	UserRedis redis.RedisConf

	// go-zero model 层缓存配置
	Cache cache.CacheConf `json:",optional"`
}
