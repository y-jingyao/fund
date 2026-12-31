package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"fundapp/internal/config"
	"fundapp/internal/datasource/eastmoney"
	funddb "fundapp/internal/db"
	"fundapp/internal/handler"
	"fundapp/internal/middleware"
	"fundapp/internal/scheduler"
	"fundapp/internal/service/auth"
	"fundapp/internal/service/fund"
	"fundapp/internal/service/holding"
	syncsvc "fundapp/internal/service/sync"
	"fundapp/internal/service/syslog"
	"fundapp/internal/service/tradecal"
	"fundapp/internal/service/transaction"
	"fundapp/internal/service/updater"
	"fundapp/internal/version"

	"github.com/gin-gonic/gin"
)

// tradeDayStore 在 tradecal 包中通过 NewGormStore 提供。

func main() {
	configPath := "config/config.json"
	if v := os.Getenv("FUN_CONFIG"); v != "" {
		configPath = v
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		log.Fatalf("invalid timezone %q: %v", cfg.TimeZone, err)
	}

	gdb, err := funddb.Open(cfg.DBPath())
	if err != nil {
		log.Fatalf("open db: %v", err)
	}

	ctx := context.Background()

	// 系统操作日志与认证
	sysSvc := syslog.New(gdb)
	sysSvc.Add(ctx, "system", "服务启动（版本 "+version.Version+"）")
	authSvc := auth.New(gdb, cfg.SessionTTLHours)
	if err := authSvc.EnsureAdmin(ctx, cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Printf("warn: %v", err)
	}

	// 数据源与核心服务
	em := eastmoney.New(time.Duration(cfg.HTTPTimeoutSeconds) * time.Second)
	calStore := tradecal.NewGormStore(gdb)
	cal := tradecal.NewCalendar(loc, calStore, em)
	if err := cal.Load(ctx); err != nil {
		log.Fatalf("load calendar: %v", err)
	}

	holdSvc := holding.New(gdb)
	txSvc := transaction.New(gdb, cal, holdSvc)
	fundSvc := fund.New(gdb, em)
	syncSvc := syncsvc.New(gdb, em, holdSvc, txSvc, cal, cfg, loc)

	// 启动时自动同步交易日历（保证 T 日判断全自动）
	go func() {
		if err := syncSvc.SyncCalendar(ctx); err != nil {
			log.Printf("calendar sync failed: %v", err)
		}
	}()

	// 定时任务
	sched := scheduler.New(cfg, syncSvc, gdb)
	sched.Start()
	defer sched.Stop()

	// HTTP 路由
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		SkipPaths: []string{"/api/auth/me"},
	}))
	r.Use(middleware.AccessLog(gdb))

	authH := handler.NewAuthHandler(authSvc, cfg.SecureCookie, cfg.SessionTTLHours, sysSvc)
	api := r.Group("/api")
	{
		api.POST("/auth/login", authH.Login)
	}
	protected := api.Group("")
	protected.Use(middleware.RequireAuth(authSvc))
	{
		protected.POST("/auth/logout", authH.Logout)
		protected.GET("/auth/me", authH.Me)
		protected.PUT("/auth/password", authH.ChangePassword)
		protected.PUT("/auth/username", authH.ChangeUsername)

		fundH := handler.NewFundHandler(fundSvc)
		protected.GET("/funds", fundH.List)
		protected.POST("/funds", fundH.Create)
		protected.GET("/funds/search", fundH.Search)
		protected.GET("/funds/:id", fundH.Get)
		protected.PUT("/funds/:id", fundH.Update)
		protected.DELETE("/funds/:id", fundH.Delete)
		protected.POST("/funds/:id/archive", fundH.Archive)
		protected.POST("/funds/:id/restore", fundH.Restore)
		protected.POST("/funds/:id/refresh", fundH.RefreshProfile)

		navH := handler.NewNavHandler(gdb, holdSvc, syncSvc)
		protected.GET("/funds/:id/navs", navH.ListNavs)
		protected.GET("/funds/:id/navs/latest", navH.LatestNav)
		protected.POST("/funds/:id/navs/sync", navH.SyncNav)
		protected.GET("/funds/:id/dividends", navH.Dividends)
		manualNavH := handler.NewManualNavHandler(gdb, holdSvc, txSvc)
		protected.POST("/funds/:id/navs/manual", manualNavH.Create)

		txH := handler.NewTransactionHandler(txSvc)
		protected.GET("/transactions", txH.List)
		protected.POST("/transactions", txH.Create)
		protected.GET("/transactions/:id", txH.Get)
		protected.PUT("/transactions/:id", txH.Update)
		protected.DELETE("/transactions/:id", txH.Delete)
		protected.POST("/transactions/:id/cancel", txH.Cancel)
		protected.POST("/transactions/:id/confirm", txH.Confirm)

		holdH := handler.NewHoldingHandler(holdSvc, gdb)
		protected.GET("/holdings", holdH.List)
		protected.GET("/holdings/:id", holdH.Get)
		protected.GET("/opening-balances", holdH.ListOpeningBalances)
		protected.DELETE("/opening-balances/:id", holdH.DeleteOpeningBalance)
		protected.GET("/dashboard/summary", holdH.DashboardSummary)
		protected.GET("/dashboard/trends", holdH.DashboardTrends)
		protected.GET("/dashboard/allocation", holdH.DashboardAllocation)
		protected.GET("/dashboard/category-trends", holdH.DashboardCategoryTrends)
		protected.GET("/dashboard/fund-trends", holdH.DashboardFundTrends)

		syncH := handler.NewSyncHandler(syncSvc)
		protected.GET("/sync/status", syncH.Status)
		protected.POST("/sync/run", syncH.Run)

		logsH := handler.NewLogsHandler(gdb, syncSvc)
		protected.GET("/logs", logsH.SyncLogs)
		protected.GET("/logs/access", logsH.AccessLogs)
		protected.GET("/logs/system", logsH.SystemLogs)

		settingsH := handler.NewSettingsHandler(sched, sysSvc)
		protected.GET("/settings/cron", settingsH.GetCron)
		protected.PUT("/settings/cron", settingsH.UpdateCron)

		sysH := handler.NewSystemHandler(updater.New(cfg), sysSvc)
		protected.GET("/system/version", sysH.Version)
		protected.POST("/system/update", sysH.Update)
	}

	// 前端静态文件托管（SPA 路由回退到 index.html）；未知的 /api 路径返回 JSON 404，
	// 避免前端把 index.html 当作 API 数据解析而崩溃。
	r.NoRoute(func(c *gin.Context) {
		if len(c.Request.URL.Path) >= 5 && c.Request.URL.Path[:5] == "/api/" {
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
			return
		}
		if info, err := os.Stat(cfg.WebDist); err == nil && info.IsDir() {
			path := filepath.Join(cfg.WebDist, c.Request.URL.Path)
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				c.File(path)
				return
			}
			c.File(filepath.Join(cfg.WebDist, "index.html"))
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	})
	if info, err := os.Stat(cfg.WebDist); err == nil && info.IsDir() {
		log.Printf("serving web dist from %s", cfg.WebDist)
	}

	srv := &http.Server{Addr: cfg.Addr, Handler: r}
	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
