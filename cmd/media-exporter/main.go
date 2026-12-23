package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kaze-kaze/media-exporter/internal/config"
	"github.com/kaze-kaze/media-exporter/internal/probe"
	"github.com/kaze-kaze/media-exporter/internal/runner"
	serverpkg "github.com/kaze-kaze/media-exporter/internal/server"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "/etc/media-exporter/config.json", "path to the JSON configuration file")
	checkConfig := flag.Bool("check-config", false, "validate the configuration and exit")
	showVersion := flag.Bool("version", false, "print version information and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("media-exporter %s (commit %s, built %s)\n", version, commit, date)
		return nil
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}
	if *checkConfig {
		if cfg.Language == "zh" {
			fmt.Println("配置文件有效")
		} else {
			fmt.Println("configuration is valid")
		}
		return nil
	}

	logger := log.New(os.Stderr, "media-exporter: ", log.Ldate|log.Ltime|log.LUTC)
	engine := runner.New(cfg, probe.Catalog(), nil)
	engine.LogTo(logger)
	server, err := serverpkg.New(cfg, engine, serverpkg.BuildInfo{Version: version, Commit: commit}, logger)
	if err != nil {
		return fmt.Errorf("create HTTP server: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go engine.Run(runCtx)

	serveErrors := make(chan error, 1)
	go func() {
		logger.Printf(message(cfg.Language, "listening on %s", "正在监听 %s"), cfg.Listen)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErrors <- err
		}
		close(serveErrors)
	}()

	select {
	case <-ctx.Done():
		logger.Print(message(cfg.Language, "shutdown requested", "收到停止信号"))
	case err := <-serveErrors:
		if err != nil {
			cancel()
			return fmt.Errorf("HTTP server failed: %w", err)
		}
	}
	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}
	return nil
}

func message(language, english, chinese string) string {
	if language == "zh" {
		return chinese
	}
	return english
}
