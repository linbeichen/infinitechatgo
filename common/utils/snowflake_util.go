package utils

// 生成 64 位的唯一 ID

import (
	"log"
	"sync"

	"github.com/bwmarrin/snowflake"
)

const (
	WorkerID     int64 = 1 // 机器 ID (0-31)
	DataCenterID int64 = 1 // 数据中心 ID (0-31)
)

var (
	node *snowflake.Node
	once sync.Once
)

/*
 * 在首次请求 ID 时创建生成器
 */
func initNode() {
	// once.Do 确保 在多个 goroutine 中也只创建一次 node
	// 从而避免生成重复ID
	once.Do(func() {
		nodeID := (DataCenterID << 5) | WorkerID
		var err error
		node, err = snowflake.NewNode(nodeID)
		if err != nil {
			log.Fatalf("初始化 Snowflake 节点失败: %v", err)
		}
		log.Println("Snowflake 节点初始化完成！")
	})
}

func NextId() int64 {
	initNode() // 确保已初始化
	return node.Generate().Int64()
}

func NextIdStr() string {
	initNode() // 确保已初始化
	return node.Generate().String()
}
