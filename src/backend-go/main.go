// Command backend-go is the AI Learning Platform's Go backend. One binary,
// several commands (D-016 Q-1, D-033):
//
//	backend-go [api]     the HTTP API (the default)
//	backend-go worker    runs queued jobs (Asynq, Redis)
//	backend-go scheduler runs the scheduled jobs on one leader at a time
//	backend-go ping      enqueues the test job and waits for a worker to
//	                     run it (exit 0), or 30 s (exit 1): a queue check
//	backend-go migrate   applies the schema migrations (package migrations)
//	                     and exits; run before the others
//
// The schema belongs to the goose migrations in ./migrations (WP-15).
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/web"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/scheduler"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/routes"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/worker"
	// [IMPORTS]
)

func main() {
	if err := run(); err != nil {
		log.Fatal().Err(err).Msg("backend stopped")
	}
}

func setupLogging(cfg *utils.Config) {
	// LOG_LEVEL is upper case in .env.be (Python logging names).
	level, err := zerolog.ParseLevel(strings.ToLower(cfg.LogLevel))
	if err != nil || cfg.LogLevel == "" {
		level = zerolog.InfoLevel
	}
	zerolog.SetGlobalLevel(level)
	if !cfg.IsProduction() {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})
	}
}

func run() error {
	// migrate runs before the services and needs only DATABASE_URL, so
	// it skips the full configuration check.
	if len(os.Args) > 1 && os.Args[1] == "migrate" {
		return runMigrate()
	}
	cfg, err := utils.LoadConfig()
	if err != nil {
		return err
	}
	setupLogging(cfg)

	command := "api"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	switch command {
	case "api":
		return runAPI(cfg)
	case "worker":
		return runWorker(cfg)
	case "scheduler":
		return runScheduler(cfg)
	case "ping":
		return runPing(cfg)
	default:
		return fmt.Errorf("unknown command %q: use api, worker, scheduler, ping or migrate", command)
	}
}

// openDB connects and checks the schema version. Only `migrate` changes
// the schema; the services check that it is the version they were
// written against.
func openDB(cfg *utils.Config) (*gorm.DB, error) {
	db, err := utils.InitDB(cfg)
	if err != nil {
		return nil, err
	}
	version, want, err := utils.CheckSchema(db)
	if err != nil {
		return nil, err
	}
	if version != want {
		log.Warn().Int64("found", version).Int64("expected", want).
			Msg("database schema revision differs from the one this backend was written for")
	}
	return db, nil
}

// runMigrate applies the pending migrations under an advisory lock and
// exits. A database at the last Alembic revision is stamped; one at an
// older revision, or with someone else's tables, is refused unchanged.
func runMigrate() error {
	if os.Getenv("ENVIRONMENT") != "production" {
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})
	}
	url, err := utils.LoadDatabaseURL()
	if err != nil {
		return err
	}
	dsn, err := utils.PostgresDSN(url)
	if err != nil {
		return err
	}
	// A migration's NOTICE says what it changed in the data (00003: each
	// suffixed ID number), so it goes to the log, not nowhere.
	db, err := migrations.Open(dsn, func(msg string) {
		log.Warn().Str("notice", msg).Msg("migration notice")
	})
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := signalContext()
	defer cancel()
	res, err := migrations.Run(ctx, db)
	if res.Stamped {
		log.Info().Str("alembic_revision", migrations.AlembicHead).
			Msg("database was at the last Alembic revision: baseline recorded as applied, not run")
	}
	for _, f := range res.Applied {
		log.Info().Str("file", f).Msg("migration applied")
	}
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	log.Info().Int64("version", res.Version).Int("applied", len(res.Applied)).Msg("schema is up to date")
	return nil
}

func dbReady(db *gorm.DB) func(context.Context) error {
	return func(ctx context.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	}
}

func redisReady(rdb redis.UniversalClient) func(context.Context) error {
	return func(ctx context.Context) error { return rdb.Ping(ctx).Err() }
}

func runAPI(cfg *utils.Config) error {
	db, err := openDB(cfg)
	if err != nil {
		return err
	}
	// The API enqueues nothing yet; Redis is only reported by
	// /health/ready, and its absence does not stop the API (D-016 Q-5).
	rdb, err := queue.OpenRedis(cfg.RedisURL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	// Background work stops with the server.
	bg, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()
	e, err := newServer(bg, cfg, db, rdb)
	if err != nil {
		return err
	}

	// The AI providers and models are in Admin Settings (D-027), not here.
	log.Info().Str("environment", cfg.Environment).Msg("Starting AI Learning Platform Backend (Go)")
	errc := make(chan error, 1)
	go func() {
		errc <- e.Start(net.JoinHostPort(cfg.Host, cfg.Port))
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-quit:
	}
	log.Info().Msg("Shutting down backend")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return e.Shutdown(ctx)
}

// announceSetup logs the first-run setup code while no admin account
// exists. A configured SETUP_CODE is never logged; a generated one has to
// be, since the log is how its owner learns it.
func announceSetup(setup *service.SetupService) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	required, err := setup.Required(ctx)
	if err != nil {
		log.Error().Err(err).Msg("setup.check_failed")
		return
	}
	if !required {
		return
	}
	code, generated := setup.GeneratedCode()
	if !generated {
		log.Warn().Msg("No admin account exists yet: open /setup in the web app and enter SETUP_CODE")
		return
	}
	log.Warn().Str("setup_code", code).
		Msg("No admin account exists yet: open /setup in the web app and enter this setup code " +
			"(it changes on every restart; set SETUP_CODE to fix it)")
}

// openStorage connects to the file bucket (MinIO, D-010), giving it a
// minute: in Compose the API waits for MinIO's healthcheck, but a slow
// start should fail loudly rather than hang.
func openStorage(ctx context.Context, cfg *utils.Config) (storage.Store, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	store, err := storage.NewMinIO(ctx, storage.Config{
		Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
		Bucket: cfg.S3Bucket, Region: cfg.S3Region, UseSSL: cfg.S3UseSSL,
	})
	if err != nil {
		return nil, err
	}
	log.Info().Str("endpoint", cfg.S3Endpoint).Str("bucket", cfg.S3Bucket).Msg("file storage ready")
	return store, nil
}

// newServer wires repositories, services and handlers into an Echo app, and
// starts the background workers, which run until bg ends.
func newServer(bg context.Context, cfg *utils.Config, db *gorm.DB, rdb redis.UniversalClient) (*echo.Echo, error) {
	// [MIGRATE]

	userRepo := repository.NewUserRepository(db)
	blacklistRepo := repository.NewTokenBlacklistRepository(db)
	classRepo := repository.NewClassRepository(db)
	enrollmentRepo := repository.NewEnrollmentRepository(db)
	taskRepo := repository.NewTaskRepository(db)
	sessionRepo := repository.NewSessionRepository(db)
	chatHistoryRepo := repository.NewChatHistoryRepository(db)
	tutorAgentRepo := repository.NewTutorAgentRepository(db)
	catalogRepo := repository.NewAdminCatalogRepository(db)
	materialRepo := repository.NewMaterialRepository(db)
	taskImageRepo := repository.NewTaskImageRepository(db)
	literacyRepo := repository.NewLiteracyRepository(db)
	teacherDashboardRepo := repository.NewTeacherDashboardRepository(db)
	adminInsightsRepo := repository.NewAdminInsightsRepository(db)
	literacyTestRepo := repository.NewLiteracyTestRepository(db)
	studentDashboardRepo := repository.NewStudentDashboardRepository(db)
	// [REPOS-INIT]

	store, err := openStorage(bg, cfg)
	if err != nil {
		return nil, err
	}

	box, err := utils.NewSecretBox(cfg.EncryptionKey)
	if err != nil {
		return nil, err
	}
	literacyTestService := service.NewLiteracyTestService(literacyTestRepo)
	// Submit queues each essay for AI grading (PRD p.17, WP-7).
	literacyTestService.SetEssayQueuer(service.NewEssayQueue(repository.NewEssayRepository(db), queue.NewClient(rdb), queue.SourceAPI))
	llmOpts := llm.OptionsFromConfig(cfg)
	aiSettingsService := service.NewAISettingsService(repository.NewAISettingsRepository(db), box, cfg.LLMInternalHosts,
		func(ctx context.Context, t llm.Target) (time.Duration, error) { return llm.ListModels(ctx, t, llmOpts) },
		literacyTestService)
	// The .env.be provider becomes the first connection, once (D-027 Q-2).
	envTarget, envOK := llm.EnvTarget(cfg)
	aiSettingsService.Start(bg, envTarget, envOK, cfg.LLMMultimodal)
	llmService := llm.NewService(cfg, aiSettingsService.ChatTarget)
	agents := agent.NewRegistry(llmService)
	jwt := utils.NewJWT(cfg.SecretKey, utils.AccessTokenTTL)
	authService := service.NewAuthService(userRepo, blacklistRepo, jwt)
	classService := service.NewClassService(classRepo, userRepo, enrollmentRepo)
	enrollmentService := service.NewEnrollmentService(enrollmentRepo, classRepo)
	tutorAgentService := service.NewTutorAgentService(tutorAgentRepo)
	tutorAgentService.SetClasses(classRepo)
	taskService := service.NewTaskService(taskRepo, classRepo, enrollmentRepo, tutorAgentService)
	analyticsService := service.NewAnalyticsService(db)
	sessionService := service.NewSessionService(sessionRepo, taskRepo, classRepo, enrollmentRepo, analyticsService)
	taskEndService := service.NewTaskEndService(taskRepo, classRepo, sessionRepo, sessionService)
	// Complete task queues the chat for ICAP classification (I-1, SS-4).
	icapRepo := repository.NewICAPRepository(db)
	icapQueue := service.NewICAPQueue(icapRepo, queue.NewClient(rdb), queue.SourceAPI)
	sessionService.SetChatQueuer(icapQueue)
	aiSettingsService.OnICAPChange(icapQueue.RequeueFailed)
	taskService.SetChats(sessionService)
	taskService.SetTaskEnds(taskEndService)
	classService.SetTaskEnds(taskEndService)
	conversationService := service.NewConversationService(sessionService, chatHistoryRepo, agents,
		analyticsService, tutorAgentService)
	setupService, err := service.NewSetupService(userRepo, cfg.SetupCode)
	if err != nil {
		return nil, err
	}
	userAdminService := service.NewUserAdminService(userRepo, classRepo, analyticsService, adminInsightsRepo)
	adminDashboardService := service.NewAdminDashboardService(userRepo, adminInsightsRepo)
	catalogService := service.NewAdminCatalogService(catalogRepo, classService, taskService)
	materialService := service.NewMaterialService(materialRepo, classRepo, enrollmentRepo, store)
	classService.AddFiles(materialService)
	taskImageService := service.NewTaskImageService(taskImageRepo, classRepo, enrollmentRepo, store)
	classService.AddFiles(taskImageService)
	classCopyService := service.NewClassCopyService(classService, repository.NewClassCopyRepository(db), store)
	taskService.SetInstructions(taskImageService)
	conversationService.SetTaskImages(taskImageService, aiSettingsService.ChatMultimodal)
	// The tutor's web search and fetch (D-035).
	conversationService.SetWebTools(aiSettingsService.WebTools, web.NewClient())
	// Students' own images (D-031 Q-1) and summaries of long chats (Q-2).
	chatImageService := service.NewChatImageService(repository.NewChatImageRepository(db), sessionService, store,
		aiSettingsService.ChatMultimodal)
	classService.AddFiles(chatImageService)
	taskService.AddTaskFiles(chatImageService)
	conversationService.SetChatImages(chatImageService)
	conversationService.SetSummarizer(summarizer(llmService))
	literacyService := service.NewLiteracyService(literacyRepo)
	teacherDashboardService := service.NewTeacherDashboardService(teacherDashboardRepo)
	literacyBankService := service.NewLiteracyBankService(repository.NewLiteracyBankRepository(db), store)
	studentDashboardService := service.NewStudentDashboardService(studentDashboardRepo, literacyTestService)
	// [SERVICES-INIT]

	healthHandler := handler.NewHealthHandler(
		handler.ReadyCheck{Name: "storage", Check: store.Ready},
		handler.ReadyCheck{Name: "redis", Check: redisReady(rdb)},
	)
	authHandler := handler.NewAuthHandler(authService, cfg)
	classHandler := handler.NewClassHandler(classService)
	enrollmentHandler := handler.NewEnrollmentHandler(enrollmentService, catalogService)
	taskHandler := handler.NewTaskHandler(taskService)
	chatHandler := handler.NewChatHandler(sessionService, conversationService, chatImageService)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, sessionService)
	setupHandler := handler.NewSetupHandler(setupService)
	adminHandler := handler.NewAdminHandler(userAdminService, adminDashboardService)
	agentHandler := handler.NewAgentHandler(tutorAgentService)
	agentHandler.SetWebAvailable(aiSettingsService.WebAvailable)
	catalogHandler := handler.NewCatalogHandler(catalogService, materialService, classCopyService)
	taskImageHandler := handler.NewTaskImageHandler(taskImageService)
	literacyHandler := handler.NewLiteracyHandler(literacyService, teacherDashboardService)
	studentHandler := handler.NewStudentHandler(literacyTestService, studentDashboardService)
	bankHandler := handler.NewLiteracyBankHandler(literacyBankService)
	aiSettingsHandler := handler.NewAISettingsHandler(aiSettingsService)
	chatReviewService := service.NewChatReviewService(repository.NewChatReviewRepository(db), classRepo)
	chatReviewHandler := handler.NewChatReviewHandler(chatReviewService)
	// Analytics events go on the low queue; a worker writes them (WP-11).
	emitter := events.NewQueueEmitter(queue.NewClient(rdb), events.SourceAPI)
	for _, h := range []interface{ SetEvents(events.Emitter) }{
		authService, userAdminService, classService, enrollmentService, taskService, sessionService,
		conversationService, materialService, chatReviewService, literacyTestService, literacyService,
		aiSettingsService,
	} {
		h.SetEvents(emitter)
	}
	// [HANDLERS-INIT]

	router := routes.Router{
		Health:     healthHandler,
		Auth:       authHandler,
		Class:      classHandler,
		Enrollment: enrollmentHandler,
		Task:       taskHandler,
		Chat:       chatHandler,
		Analytics:  analyticsHandler,
		Setup:      setupHandler,
		Admin:      adminHandler,
		Agent:      agentHandler,
		Catalog:    catalogHandler,
		TaskImage:  taskImageHandler,
		Literacy:   literacyHandler,
		Bank:       bankHandler,
		Student:    studentHandler,
		AISettings: aiSettingsHandler,
		ChatReview: chatReviewHandler,
	}
	// [ROUTER-HANDLERS-INIT]

	e := echo.New()
	e.HideBanner, e.HidePort = true, true
	e.HTTPErrorHandler = utils.ErrorHandler
	e.JSONSerializer = utils.JSONSerializer{}

	matcher := routes.MustSetup(e, &router, mw.NewAuth(authService).WithLiteracyGate(literacyTestService))
	announceSetup(setupService)
	// CORS wraps everything, redirects and errors included, as Starlette's
	// middleware does.
	e.Pre(mw.CORS(cfg.CORSOrigins))
	e.Pre(mw.Routing(matcher))
	e.Use(echomw.Recover())
	e.Use(echomw.RequestLoggerWithConfig(echomw.RequestLoggerConfig{
		LogMethod: true, LogURIPath: true, LogStatus: true, LogLatency: true,
		LogValuesFunc: func(c echo.Context, v echomw.RequestLoggerValues) error {
			log.Info().Str("method", v.Method).Str("path", v.URIPath).Int("status", v.Status).
				Dur("latency", v.Latency).Msg("request")
			return nil
		},
	}))
	return e, nil
}

// summarizer asks the Chat model for the summary of a long chat (D-031 Q-2).
func summarizer(svc *llm.Service) func(ctx context.Context, msgs []llm.Message) (string, error) {
	return func(ctx context.Context, msgs []llm.Message) (string, error) {
		resp, err := svc.Generate(ctx, msgs, llm.Params{})
		if err != nil {
			return "", err
		}
		if resp.Content == nil {
			return "", errors.New("empty summary")
		}
		return *resp.Content, nil
	}
}

// signalContext ends on SIGINT or SIGTERM.
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

// serveProbes serves /api/v1/health/live and /ready on HOST:PORT for the
// worker and the scheduler, so the image's HEALTHCHECK works for all three
// commands. It stops when ctx ends.
func serveProbes(ctx context.Context, cfg *utils.Config, checks ...handler.ReadyCheck) {
	h := handler.NewHealthHandler(checks...)
	e := echo.New()
	e.HideBanner, e.HidePort = true, true
	e.GET("/api/v1/health/live", h.Live)
	e.GET("/api/v1/health/ready", h.Ready)
	go func() {
		if err := e.Start(net.JoinHostPort(cfg.Host, cfg.Port)); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("probe server stopped")
		}
	}()
	go func() {
		<-ctx.Done()
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = e.Shutdown(stop)
	}()
}

// openQueue opens Redis and waits until it answers: the worker and the
// scheduler have nothing to do without it.
func openQueue(ctx context.Context, cfg *utils.Config) (redis.UniversalClient, error) {
	rdb, err := queue.OpenRedis(cfg.RedisURL)
	if err != nil {
		return nil, err
	}
	if err := queue.WaitForRedis(ctx, rdb); err != nil {
		rdb.Close()
		return nil, err
	}
	return rdb, nil
}

func runWorker(cfg *utils.Config) error {
	ctx, stop := signalContext()
	defer stop()
	db, err := openDB(cfg)
	if err != nil {
		return err
	}
	store, err := openStorage(ctx, cfg)
	if err != nil {
		return err
	}
	rdb, err := openQueue(ctx, cfg)
	if err != nil {
		return err
	}
	defer rdb.Close()

	images := service.NewTaskImageService(repository.NewTaskImageRepository(db), repository.NewClassRepository(db),
		repository.NewEnrollmentRepository(db), store)
	serveProbes(ctx, cfg,
		handler.ReadyCheck{Name: "redis", Check: redisReady(rdb)},
		handler.ReadyCheck{Name: "database", Check: dbReady(db)},
		handler.ReadyCheck{Name: "storage", Check: store.Ready},
	)
	srv := worker.NewServer(rdb, worker.Config{Concurrency: cfg.WorkerConcurrency, ShutdownTimeout: 30 * time.Second})
	sessionRepo := repository.NewSessionRepository(db)
	taskRepo, classRepo := repository.NewTaskRepository(db), repository.NewClassRepository(db)
	chats := service.NewSessionService(sessionRepo, taskRepo, classRepo, repository.NewEnrollmentRepository(db),
		service.NewAnalyticsService(db))
	// Chats locked by the task end are queued for ICAP classification (E-3).
	icapRepo := repository.NewICAPRepository(db)
	chats.SetChatQueuer(service.NewICAPQueue(icapRepo, queue.NewClient(rdb), queue.SourceScheduler))
	ends := service.NewTaskEndService(taskRepo, classRepo, sessionRepo, chats)
	// One sweep job removes both kinds of editor images nobody saved.
	// Chat images nobody sent go in the same sweep (D-031 Q-1).
	chatImages := service.NewChatImageService(repository.NewChatImageRepository(db), chats, store, nil)
	sweep := service.ImageSweepers{images, service.NewLiteracyBankService(repository.NewLiteracyBankRepository(db), store), chatImages}
	box, err := utils.NewSecretBox(cfg.EncryptionKey)
	if err != nil {
		return err
	}
	// The ICAP and essay jobs' connection, model and prompt come from Admin
	// Settings on every run (D-027); the worker never tests or imports
	// connections.
	aiSettings := service.NewAISettingsService(repository.NewAISettingsRepository(db), box, cfg.LLMInternalHosts, nil, nil)
	caller := service.NewJobCaller(llm.OptionsFromConfig(cfg))
	icap := service.NewICAPService(icapRepo, aiSettings.JobTarget, caller)
	essays := service.NewEssayGradingService(repository.NewEssayRepository(db), aiSettings.JobTarget, caller)
	// The worker's own events (task end, classification, essays) and the
	// writer of every event (WP-11).
	emitter := events.NewQueueEmitter(queue.NewClient(rdb), events.SourceWorker)
	chats.SetEvents(emitter)
	icap.SetEvents(emitter)
	essays.SetEvents(emitter)
	return worker.Run(ctx, srv, worker.NewMux(sweep, ends, icap, essays, repository.NewAnalyticsEventRepository(db)))
}

func runScheduler(cfg *utils.Config) error {
	ctx, stop := signalContext()
	defer stop()
	overrides, err := scheduler.ParseCronOverrides(cfg.SchedulerCronOverrides)
	if err != nil {
		return err
	}
	db, err := openDB(cfg)
	if err != nil {
		return err
	}
	rdb, err := openQueue(ctx, cfg)
	if err != nil {
		return err
	}
	defer rdb.Close()

	taskRepo, classRepo := repository.NewTaskRepository(db), repository.NewClassRepository(db)
	ends := service.NewTaskEndService(taskRepo, classRepo, repository.NewSessionRepository(db), nil)
	q := queue.NewClient(rdb)
	// Only reads (rule 12): the sweeps find stuck chats and essays, the
	// worker runs them.
	stuck := service.NewICAPQueue(repository.NewICAPRepository(db), q, queue.SourceScheduler)
	essays := service.NewEssayQueue(repository.NewEssayRepository(db), q, queue.SourceScheduler)
	jobs, err := scheduler.ApplyOverrides(scheduler.Jobs(q, ends, stuck, essays), overrides)
	if err != nil {
		return err
	}
	if err := errors.Join(scheduler.Validate(jobs), scheduler.CheckPaused(jobs, cfg.SchedulerPausedJobs)); err != nil {
		return err
	}
	runner := scheduler.NewRunner(jobs, cfg.SchedulerPausedJobs, repository.NewSchedulerRunRepository(db),
		scheduler.NewRedisTicks(rdb), utils.Now)
	serveProbes(ctx, cfg,
		handler.ReadyCheck{Name: "redis", Check: redisReady(rdb)},
		handler.ReadyCheck{Name: "database", Check: dbReady(db)},
	)
	for _, j := range jobs {
		log.Info().Str("job", j.Name).Str("cron", j.Cron).Bool("paused", slices.Contains(cfg.SchedulerPausedJobs, j.Name)).
			Msg("scheduler.job")
	}
	svc := scheduler.NewService(rdb, jobs, cfg.SchoolLocation, instanceID(), runner, scheduler.DefaultTiming)
	return svc.Run(ctx)
}

// instanceID names this scheduler in the lease: the host (the container
// id in Compose) and a random suffix, so two processes on one host differ.
func instanceID() string {
	host, _ := os.Hostname()
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return host + "-" + hex.EncodeToString(b)
}

// pingWait is how long ping waits for a worker; its test waits less.
var pingWait = 30 * time.Second

func runPing(cfg *utils.Config) error {
	ctx, cancel := context.WithTimeout(context.Background(), pingWait)
	defer cancel()
	rdb, err := openQueue(ctx, cfg)
	if err != nil {
		return err
	}
	defer rdb.Close()
	id := "system:ping:" + utils.Now().Format(time.RFC3339Nano)
	if err := queue.NewClient(rdb).Enqueue(ctx, queue.Task{
		Type: queue.TypePing, ID: id, Source: queue.SourceSystem, Retention: time.Hour,
	}); err != nil {
		return err
	}
	inspector := asynq.NewInspectorFromRedisClient(rdb)
	for {
		info, err := inspector.GetTaskInfo(queue.Default, id)
		if err == nil && info.State == asynq.TaskStateCompleted {
			log.Info().Str("id", id).Str("result", string(info.Result)).Msg("ping completed by a worker")
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("ping %s not run by a worker within %.0f s (is the worker up?)", id, pingWait.Seconds())
		case <-time.After(250 * time.Millisecond):
		}
	}
}
