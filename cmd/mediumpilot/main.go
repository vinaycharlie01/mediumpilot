// Command mediumpilot is a local MCP server for reading a Medium feed and
// preparing Markdown drafts for manual publishing.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/vinaycharlie01/mediumpilot/internal/adapters/inbound/mcp"
	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/browser"
	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/clipboard"
	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/excalidraw"
	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/filesystem"
	"github.com/vinaycharlie01/mediumpilot/internal/adapters/outbound/medium"
	"github.com/vinaycharlie01/mediumpilot/internal/application/services"
	"github.com/vinaycharlie01/mediumpilot/internal/config"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mediumpilot:", err)
		os.Exit(1)
	}
}

func run() (err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("find home directory: %w", err)
	}
	cfg, err := config.Load(os.Getenv, home)
	if err != nil {
		return err
	}
	feedURL, err := feedURL(cfg)
	if err != nil {
		return err
	}
	// Logs must stay off stdout, which carries the MCP protocol.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	drafts, err := filesystem.NewDraftRepository(cfg.DraftsDir, logger)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, drafts.Close()) }()

	renderer, err := excalidraw.NewRenderer()
	if err != nil {
		return err
	}
	articles := medium.NewRSSRepository(feedURL, cfg.HTTPTimeout, logger)
	desktopBrowser := browser.New(runtime.GOOS, browser.Exec, logger)
	desktopClipboard := clipboard.New(runtime.GOOS, clipboard.Exec, logger)

	articleService := services.NewArticleService(articles)
	draftService := services.NewDraftService(drafts, time.Now, randomSuffix)
	server := mcp.NewServer(
		version,
		articleService,
		draftService,
		services.NewImportService(articleService, draftService),
		services.NewDiagramService(drafts, drafts, renderer),
		services.NewPublishingService(drafts, drafts, desktopBrowser, desktopClipboard),
		logger,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("mediumpilot started", "version", version, "feed_configured", feedURL != "")
	defer logger.Info("mediumpilot stopped")
	if err := server.Run(ctx); err != nil && ctx.Err() == nil {
		return fmt.Errorf("serve mcp: %w", err)
	}
	return nil
}

// feedURL returns "" when no feed is configured.
func feedURL(cfg config.Config) (string, error) {
	switch {
	case cfg.Username != "":
		return medium.UserFeedURL(cfg.Username)
	case cfg.Publication != "":
		return medium.PublicationFeedURL(cfg.Publication)
	case cfg.Topic != "":
		return medium.TopicFeedURL(cfg.Topic)
	case cfg.FeedURL != "":
		return medium.CustomFeedURL(cfg.FeedURL)
	default:
		return "", nil
	}
}

// randomSuffix has 40 random bits, enough for drafts that share a day and title.
func randomSuffix() string { return strings.ToLower(rand.Text()[:8]) }
