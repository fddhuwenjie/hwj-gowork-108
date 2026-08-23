// Command server 深海养殖网箱疫病监测、转场与放养许可服务入口。
// 读取 PORT 与 DB_PATH，提供 /healthz、结构化日志、优雅关闭与后台作业调度。
package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"hwj-gowork-108/internal/audit"
	"hwj-gowork-108/internal/clock"
	"hwj-gowork-108/internal/config"
	"hwj-gowork-108/internal/httpx"
	"hwj-gowork-108/internal/jobs"
	"hwj-gowork-108/internal/logging"
	"hwj-gowork-108/internal/service"
	"hwj-gowork-108/internal/sqlite"
)

func main() {
	if err := run(); err != nil {
		// 启动失败直接输出并退出非零
		_, _ = os.Stderr.WriteString("启动失败: " + err.Error() + "\n")
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(cfg.LogLevel, os.Stdout)
	clk := clock.SystemClock{}

	db, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := sqlite.Migrate(context.Background(), db); err != nil {
		return err
	}
	store := sqlite.NewStore(db)

	// 服务公共依赖
	base := service.Base{UoW: store, Clock: clk, Audit: audit.NewRecorder(clk)}

	handlers := &httpx.Handlers{
		Farm:          &service.FarmService{Base: base},
		SeaArea:       &service.SeaAreaService{Base: base},
		Cage:          &service.CageService{Base: base},
		Batch:         &service.BatchService{Base: base},
		Feeding:       &service.FeedingService{Base: base},
		Sensor:        &service.SensorService{Base: base},
		Rule:          &service.RuleService{Base: base},
		Sampling:      &service.SamplingService{Base: base},
		Determination: &service.DeterminationService{Base: base},
		Quarantine:    &service.QuarantineService{Base: base},
		Disinfection:  &service.DisinfectionService{Base: base},
		Transfer:      &service.TransferService{Base: base, ImminentLeadHours: cfg.TransferImminentHours},
		Permit:        &service.PermitService{Base: base},
		Query:         &service.QueryService{Base: base},
		Audit:         &service.AuditService{Base: base},
	}

	// 后台作业：采样超时 / 隔离期限 / 转场临期 / 许可到期，失败自动重试，重启恢复
	jobDeps := jobs.HandlerDeps{Clock: clk, Audit: audit.NewRecorder(clk)}
	scheduler := jobs.NewScheduler(store, clk, log, cfg.JobInterval, map[string]jobs.Handler{
		"sampling_timeout":    jobs.HandleSamplingTimeout(jobDeps),
		"quarantine_deadline": jobs.HandleQuarantineDeadline(jobDeps),
		"transfer_imminent":   jobs.HandleTransferImminent(jobDeps),
		"permit_expiry":       jobs.HandlePermitExpiry(jobDeps),
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go scheduler.Start(ctx)

	srv := httpx.NewServer(cfg.Port, handlers.Router(), log, clk, db.PingContext)
	go func() {
		if err := srv.Start(); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("HTTP 服务异常退出", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	log.Info("服务已优雅关闭")
	return nil
}
