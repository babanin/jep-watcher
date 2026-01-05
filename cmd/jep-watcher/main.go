package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"

	"github.com/ivanfetch/jep-watcher/internal/claude"
	"github.com/ivanfetch/jep-watcher/internal/config"
	"github.com/ivanfetch/jep-watcher/internal/detector"
	"github.com/ivanfetch/jep-watcher/internal/notifier"
	"github.com/ivanfetch/jep-watcher/internal/scheduler"
	"github.com/ivanfetch/jep-watcher/internal/scraper"
	"github.com/ivanfetch/jep-watcher/internal/storage"
)

type App struct {
	cfg      *config.Config
	store    *storage.Storage
	scraper  *scraper.Scraper
	detector *detector.Detector
	notifier *notifier.TelegramNotifier
	claude   *claude.Client
	logger   zerolog.Logger
}

func main() {
	configPath := flag.String("config", "config.yaml", "Path to configuration file")
	debug := flag.Bool("debug", false, "Enable debug logging")
	flag.Parse()

	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	if *debug {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	} else {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load configuration")
	}

	if cfg.Telegram.BotToken == "" {
		log.Fatal().Msg("TELEGRAM_BOT_TOKEN is required")
	}
	if cfg.Telegram.ChatID == 0 {
		log.Fatal().Msg("TELEGRAM_CHAT_ID is required")
	}
	if cfg.Claude.APIKey == "" {
		log.Fatal().Msg("CLAUDE_API_KEY is required")
	}

	store, err := storage.New(cfg.DataDir)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize storage")
	}

	telegramNotifier, err := notifier.NewTelegram(cfg.Telegram.BotToken, cfg.Telegram.ChatID, cfg.JEPBaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize Telegram notifier")
	}

	app := &App{
		cfg:      cfg,
		store:    store,
		scraper:  scraper.New(cfg.JEPBaseURL),
		detector: detector.New(),
		notifier: telegramNotifier,
		claude:   claude.New(cfg.Claude.APIKey, cfg.Claude.Model, cfg.Claude.MaxTokens),
		logger:   log.Logger,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	sched := scheduler.New(cfg.CheckInterval, app.checkForChanges)
	sched.Start(ctx)

	log.Info().
		Str("interval", cfg.CheckInterval.String()).
		Str("data_dir", cfg.DataDir).
		Msg("JEP Watcher started")

	<-sigCh
	log.Info().Msg("Shutting down...")
	cancel()
	sched.Stop()
	log.Info().Msg("Shutdown complete")
}

func (a *App) checkForChanges(ctx context.Context) error {
	a.logger.Info().Msg("Checking for JEP changes...")

	storedIndex, err := a.store.LoadIndex()
	if err != nil {
		a.logger.Error().Err(err).Msg("Failed to load stored index")
		return err
	}

	isFirstRun := len(storedIndex.JEPs) == 0

	currentEntries, err := a.scraper.FetchIndex()
	if err != nil {
		a.logger.Error().Err(err).Msg("Failed to fetch JEP index")
		return err
	}

	a.logger.Info().Int("count", len(currentEntries)).Msg("Fetched JEP entries")

	if isFirstRun {
		a.logger.Info().Msg("First run - capturing initial state without notifications")
		return a.saveInitialState(currentEntries)
	}

	events := a.detector.DetectIndexChanges(storedIndex, currentEntries)
	a.logger.Info().Int("changes", len(events)).Msg("Detected index changes")

	for _, event := range events {
		if err := a.processEvent(ctx, event); err != nil {
			a.logger.Error().Err(err).
				Int("jep", event.JEPNumber).
				Str("type", string(event.Type)).
				Msg("Failed to process event")
		}

		time.Sleep(500 * time.Millisecond)
	}

	if err := a.checkContentChanges(ctx, storedIndex, currentEntries); err != nil {
		a.logger.Error().Err(err).Msg("Failed to check content changes")
	}

	newIndex := &storage.JEPIndex{JEPs: make(map[int]*storage.JEPEntry)}
	for _, entry := range currentEntries {
		newIndex.JEPs[entry.Number] = entry
	}
	if err := a.store.SaveIndex(newIndex); err != nil {
		a.logger.Error().Err(err).Msg("Failed to save index")
		return err
	}

	a.logger.Info().Msg("Check complete")
	return nil
}

func (a *App) saveInitialState(entries []*storage.JEPEntry) error {
	index := &storage.JEPIndex{JEPs: make(map[int]*storage.JEPEntry)}
	for _, entry := range entries {
		index.JEPs[entry.Number] = entry

		jep, err := a.scraper.FetchJEP(entry.Number)
		if err != nil {
			a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to fetch JEP content")
			continue
		}
		if jep != nil {
			if err := a.store.SaveJEP(jep); err != nil {
				a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to save JEP content")
			}
		}

		time.Sleep(200 * time.Millisecond)
	}

	return a.store.SaveIndex(index)
}

func (a *App) processEvent(ctx context.Context, event detector.ChangeEvent) error {
	a.logger.Info().
		Int("jep", event.JEPNumber).
		Str("type", string(event.Type)).
		Str("title", event.JEPTitle).
		Msg("Processing event")

	switch event.Type {
	case detector.ChangeTypeNew:
		return a.handleNewJEP(ctx, event)
	case detector.ChangeTypeStatus:
		return a.handleStatusChange(event)
	case detector.ChangeTypeWithdrawn:
		return a.handleWithdrawn(event)
	}

	return nil
}

func (a *App) handleNewJEP(ctx context.Context, event detector.ChangeEvent) error {
	jep, err := a.scraper.FetchJEP(event.JEPNumber)
	if err != nil {
		return err
	}

	var summary string
	if jep != nil {
		if err := a.store.SaveJEP(jep); err != nil {
			a.logger.Warn().Err(err).Int("jep", event.JEPNumber).Msg("Failed to save JEP content")
		}

		summary, err = a.claude.GenerateNewJEPSummary(ctx, jep.Title, jep.Content)
		if err != nil {
			a.logger.Warn().Err(err).Int("jep", event.JEPNumber).Msg("Failed to generate summary")
		}
	}

	entry := &storage.JEPEntry{
		Number: event.JEPNumber,
		Title:  event.JEPTitle,
		Status: event.JEPStatus,
	}

	return a.notifier.NotifyNewJEP(entry, summary)
}

func (a *App) handleStatusChange(event detector.ChangeEvent) error {
	return a.notifier.NotifyStatusChange(event)
}

func (a *App) handleWithdrawn(event detector.ChangeEvent) error {
	if err := a.store.DeleteJEP(event.JEPNumber); err != nil {
		a.logger.Warn().Err(err).Int("jep", event.JEPNumber).Msg("Failed to delete JEP content")
	}

	return a.notifier.NotifyWithdrawn(event)
}

func (a *App) checkContentChanges(ctx context.Context, storedIndex *storage.JEPIndex, currentEntries []*storage.JEPEntry) error {
	for _, entry := range currentEntries {
		if _, isNew := storedIndex.JEPs[entry.Number]; !isNew {
			continue
		}

		storedJEP, err := a.store.LoadJEP(entry.Number)
		if err != nil {
			a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to load stored JEP")
			continue
		}

		if storedJEP == nil {
			currentJEP, err := a.scraper.FetchJEP(entry.Number)
			if err != nil {
				a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to fetch JEP")
				continue
			}
			if currentJEP != nil {
				if err := a.store.SaveJEP(currentJEP); err != nil {
					a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to save JEP")
				}
			}
			continue
		}

		currentJEP, err := a.scraper.FetchJEP(entry.Number)
		if err != nil {
			a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to fetch JEP")
			continue
		}

		if currentJEP == nil {
			continue
		}

		if !storedJEP.Updated.IsZero() && !currentJEP.Updated.IsZero() {
			if !storedJEP.Updated.Before(currentJEP.Updated) {
				continue
			}
		}

		event := a.detector.DetectContentChange(storedJEP, currentJEP)
		if event != nil {
			a.logger.Info().
				Int("jep", entry.Number).
				Msg("Content change detected")

			summary, err := a.claude.GenerateDiffSummary(ctx, storedJEP.Content, currentJEP.Content)
			if err != nil {
				a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to generate diff summary")
				summary = ""
			}

			if err := a.notifier.NotifyContentChange(*event, summary); err != nil {
				a.logger.Error().Err(err).Int("jep", entry.Number).Msg("Failed to send content change notification")
			}
		}

		if err := a.store.SaveJEP(currentJEP); err != nil {
			a.logger.Warn().Err(err).Int("jep", entry.Number).Msg("Failed to save updated JEP")
		}

		time.Sleep(300 * time.Millisecond)
	}

	return nil
}
