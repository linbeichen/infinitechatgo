// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.2

package svc

import (
	"infinitechatgo/service/redpacket/api/internal/config"
	"infinitechatgo/service/redpacket/model/red_packet"
	"infinitechatgo/service/redpacket/model/red_packet_receive"
	"infinitechatgo/service/user/model/balance_log"
	"infinitechatgo/service/user/model/user_balance"
	"infinitechatgo/service/user/rpc/userrpc"

	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/zrpc"
)

type ServiceContext struct {
	Config config.Config
	Redis  *redis.Redis

	SqlConn sqlx.SqlConn

	// 模型
	RedPacketModel        *red_packet.RedPacketModel
	RedPacketReceiveModel *red_packet_receive.RedPacketReceiveModel
	UserBalanceModel      *user_balance.UserBalanceModel
	BalanceLog            *balance_log.BalanceLogModel

	// RPC
	UserRpc userrpc.UserRpc
}

func NewServiceContext(c config.Config) *ServiceContext {
	conn := sqlx.NewMysql(c.DataSource)
	redls := redis.MustNewRedis(c.Redis)

	redPacketModel := red_packet.NewRedPacketModel(conn, c.Cache)
	redPacketReceiveModel := red_packet_receive.NewRedPacketReceiveModel(conn, c.Cache)
	userBalanceModel := user_balance.NewUserBalanceModel(conn, c.Cache)
	balanceLog := balance_log.NewBalanceLogModel(conn, c.Cache)
	userRpc := userrpc.NewUserRpc(zrpc.MustNewClient(c.UserRpc))

	return &ServiceContext{
		Config:                c,
		SqlConn:               conn,
		Redis:                 redls,
		RedPacketModel:        &redPacketModel,
		RedPacketReceiveModel: &redPacketReceiveModel,
		UserBalanceModel:      &userBalanceModel,
		BalanceLog:            &balanceLog,
		UserRpc:               userRpc,
	}
}
