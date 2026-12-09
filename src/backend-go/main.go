// Command backend-go is the Go version of the AI Learning Platform API. It
// serves the same routes, request/response shapes and cookies as the
// Python backend in src/backend, against the same Alembic-managed
// database, so the frontend can use either by changing NEXT_PUBLIC_API_URL.
package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	echomw "github.com/labstack/echo/v4/middleware"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/agent"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/storage"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/handler"
	mw "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/middleware"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/transport/http/routes"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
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
	cfg, err := utils.LoadConfig()
	if err != nil {
		return err
	}
	setupLogging(cfg)

	db, err := utils.InitDB(cfg)
	if err != nil {
		return err
	}
	// The schema belongs to the Python backend's Alembic migrations; this
	// backend never changes it, only checks that it is the version it
	// was written against.
	revision, matches, err := utils.CheckSchema(db)
	if err != nil {
		return err
	}
	if !matches {
		log.Warn().Str("found", revision).Str("expected", utils.SchemaRevision).
			Msg("database schema revision differs from the one this backend was written for")
	}

	// Background work stops with the server.
	bg, stopBackground := context.WithCancel(context.Background())
	defer stopBackground()
	e, err := newServer(bg, cfg, db)
	if err != nil {
		return err
	}

	log.Info().Str("environment", cfg.Environment).Str("llm_provider", cfg.LLMProvider).
		Str("model", cfg.LLMModel).Bool("multimodal", cfg.LLMMultimodal).Msg("Starting AI Learning Platform Backend (Go)")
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
func newServer(bg context.Context, cfg *utils.Config, db *gorm.DB) (*echo.Echo, error) {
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
	// [REPOS-INIT]

	store, err := openStorage(bg, cfg)
	if err != nil {
		return nil, err
	}

	llmService := llm.NewService(cfg)
	agents, err := agent.NewRegistry(llmService)
	if err != nil {
		return nil, err
	}
	jwt := utils.NewJWT(cfg.SecretKey, utils.AccessTokenTTL)
	authService := service.NewAuthService(userRepo, blacklistRepo, jwt)
	classService := service.NewClassService(classRepo, userRepo, enrollmentRepo)
	enrollmentService := service.NewEnrollmentService(enrollmentRepo, classRepo)
	tutorAgentService := service.NewTutorAgentService(tutorAgentRepo)
	taskService := service.NewTaskService(taskRepo, classRepo, enrollmentRepo, tutorAgentService)
	analyticsService := service.NewAnalyticsService(db)
	sessionService := service.NewSessionService(sessionRepo, taskRepo, classRepo, enrollmentRepo, analyticsService)
	conversationService := service.NewConversationService(sessionService, chatHistoryRepo, agents,
		agent.NewClassifier(llmService), analyticsService, tutorAgentService)
	setupService, err := service.NewSetupService(userRepo, cfg.SetupCode)
	if err != nil {
		return nil, err
	}
	userAdminService := service.NewUserAdminService(userRepo, classRepo, analyticsService)
	catalogService := service.NewAdminCatalogService(catalogRepo, classService, taskService)
	materialService := service.NewMaterialService(materialRepo, classRepo, store)
	classService.AddFiles(materialService)
	taskImageService := service.NewTaskImageService(taskImageRepo, classRepo, enrollmentRepo, store)
	classService.AddFiles(taskImageService)
	taskService.SetInstructions(taskImageService)
	conversationService.SetTaskImages(taskImageService, cfg.LLMMultimodal)
	go taskImageService.RunSweep(bg, time.Hour)
	literacyService := service.NewLiteracyService(literacyRepo)
	teacherDashboardService := service.NewTeacherDashboardService(teacherDashboardRepo)
	// [SERVICES-INIT]

	healthHandler := handler.NewHealthHandler(store.Ready)
	authHandler := handler.NewAuthHandler(authService, cfg)
	classHandler := handler.NewClassHandler(classService)
	enrollmentHandler := handler.NewEnrollmentHandler(enrollmentService, catalogService)
	taskHandler := handler.NewTaskHandler(taskService)
	chatHandler := handler.NewChatHandler(sessionService, conversationService)
	analyticsHandler := handler.NewAnalyticsHandler(analyticsService, sessionService)
	setupHandler := handler.NewSetupHandler(setupService)
	adminHandler := handler.NewAdminHandler(userAdminService)
	agentHandler := handler.NewAgentHandler(tutorAgentService)
	catalogHandler := handler.NewCatalogHandler(catalogService, materialService)
	taskImageHandler := handler.NewTaskImageHandler(taskImageService)
	literacyHandler := handler.NewLiteracyHandler(literacyService, teacherDashboardService)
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
	}
	// [ROUTER-HANDLERS-INIT]

	e := echo.New()
	e.HideBanner, e.HidePort = true, true
	e.HTTPErrorHandler = utils.ErrorHandler
	e.JSONSerializer = utils.JSONSerializer{}

	matcher, err := routes.SetupRoutes(e, &router, mw.NewAuth(authService))
	if err != nil {
		return nil, err
	}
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
