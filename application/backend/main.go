package main

import (
	"backend/collaboration"
	"backend/explorer"
	"backend/pkg"
	"backend/router"
	setting "backend/settings"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

func main() {
	// 加载配置文件
	if err := setting.Init(); err != nil {
		log.Fatal(err)
	}
	if secret := os.Getenv("JWT_SECRET"); secret != "" {
		viper.Set("jwt.secret", secret)
	}
	if len(os.Getenv("JWT_SECRET")) < 32 || os.Getenv("BOOTSTRAP_ADMIN") == "" {
		log.Fatal("initialize application/.env and configure JWT_SECRET and bootstrap administrator before startup")
	}
	if len(os.Getenv("MYSQL_PASSWORD")) < 32 {
		log.Fatal("project database credential must be configured in application/.env")
	}
	viper.Set("mysql.password", os.Getenv("MYSQL_PASSWORD"))
	if len(os.Getenv("EDGE_PROXY_TOKEN")) < 32 || os.Getenv("EDGE_PROXY_URL") == "" || len(os.Getenv("ENTERPRISE_AUTH_TOKEN")) < 32 || len(os.Getenv("COLLABORATION_AUTH_TOKEN")) < 32 {
		log.Fatal("edge proxy and both attribute authority credentials must be configured")
	}
	// 初始化数据库
	if err := pkg.MysqlInit(); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("BOOTSTRAP_ADMIN") != "" {
		service := &collaboration.Service{Repo: &collaboration.Repository{DB: pkg.WorkspaceDB()}, HTTP: &http.Client{Timeout: 60 * time.Second}, Storage: &collaboration.Storage{APIs: strings.Split(os.Getenv("IPFS_APIS"), ","), Clusters: strings.Split(os.Getenv("IPFS_CLUSTER_APIS"), ","), Client: &http.Client{Timeout: 180 * time.Second}, Replicas: 2, ProxyURL: os.Getenv("EDGE_PROXY_URL"), ProxyToken: os.Getenv("EDGE_PROXY_TOKEN")}}
		if err := service.Bootstrap(context.Background()); err != nil {
			log.Fatal("workspace initialization: ", err)
		}
		router.Workspace = service
		go service.RunRecovery(context.Background())
	}
	ledgerExplorer, err := explorer.New(pkg.WorkspaceDB())
	if err != nil {
		log.Fatal("explorer initialization: ", err)
	}
	router.Explorer = ledgerExplorer
	go ledgerExplorer.Run(context.Background())
	// 注册路由
	r := router.SetupRouter()

	// 启动服务
	r.Run(fmt.Sprintf(":%d", viper.GetInt("app.port")))

}
