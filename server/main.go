package main

import (
	_ "embed"
	"fmt"
	"os"
	"strings"

	// 空白导入即注册：业务包在自己的 init() 里把模型、配置项与路由挂进底座。
	_ "points-hub/server/pointshub"

	"github.com/TechFunWay/fungo/core/config"
	"github.com/TechFunWay/fungo/core/daemon"
	"github.com/TechFunWay/fungo/core/feature"
	"github.com/TechFunWay/fungo/core/manifest"
	// 标准全家桶：空间域 / 业务配置 / 时间线 / 搜索 / 通知 / 备份 / 自更新 / 统计。
	// 底座已改成「不导入就不装配」，所以这一行必须写；不要哪个件就删对应导入。
	"github.com/TechFunWay/fungo/core/server"
	_ "github.com/TechFunWay/fungo/preset/dbswitch"
	_ "github.com/TechFunWay/fungo/preset/standard"
)

// appmanifest.json 是应用身份与打包元数据的唯一真源（清单坏了应用起不来，
// 这是特性不是缺陷：绝不带着错误身份继续跑）。
//
//go:embed appmanifest.json
var manifestData []byte

func main() {
	// 身份注入只此一处：端口、网关前缀、数据库文件名、发版仓库全部由清单推导。
	manifest.MustParse(manifestData).Inject()
	// 系统升级走应用自己的「版本与更新」接口（selfupdate，支持 .fpk 与桌面 tar.gz）；
	// 停掉底座 core/update 的挂载，避免两套更新入口和飞牛形态定时自动应用。
	feature.Disable("update")

	// 守护子命令：<应用> setup / start / stop / restart / status（start 支持 --open）。
	// 不是这几个子命令时 handled=false，继续走原来的前台启动，已有参数不受影响。
	// 交互式 setup 与后台守护是全应用规范（父仓库技能 app-setup，2026-12-09）。
	if handled, err := daemon.HandleCommand(os.Args[1:]); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	config.LoadDotEnv(".env", "server/.env")
	config.Parse()
	// 公开面限流默认 20/分钟对「全员共用车间 Wi-Fi」的场景太紧（扫码登录会撞 429）。
	// 未显式配置时放宽到 240；显式传 -rate-limit 或 RATE_LIMIT 仍以用户为准。
	if !rateLimitConfigured() && config.C.RateLimit == 20 {
		config.C.RateLimit = 240
	}
	server.Start()
}

func rateLimitConfigured() bool {
	if os.Getenv("RATE_LIMIT") != "" {
		return true
	}
	for _, a := range os.Args[1:] {
		if a == "-rate-limit" || a == "--rate-limit" || strings.HasPrefix(a, "-rate-limit=") || strings.HasPrefix(a, "--rate-limit=") {
			return true
		}
	}
	return false
}
