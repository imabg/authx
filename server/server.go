package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/imabg/authx/internal/app"
	"github.com/imabg/authx/internal/auth"
	"github.com/imabg/authx/internal/challenge"
	"github.com/imabg/authx/internal/httpx"
	"github.com/imabg/authx/internal/mail"
	"github.com/imabg/authx/internal/secret"
	"github.com/imabg/authx/internal/token"
	"github.com/imabg/authx/internal/users"
	"github.com/imabg/authx/pkg/config"
	"github.com/imabg/authx/pkg/db"
	"go.uber.org/zap"
)

type Server struct {
	Router http.Handler
	Logger *zap.Logger
	Config config.ApplicationConfig
	server *http.Server
	mux    *http.ServeMux
	db     *db.DB
	apps   *app.Service
	smtp   *app.SMTPStore
	auth   *auth.Service
	tokens token.IService
	users  *users.Service
}

func Setup(cfg config.ApplicationConfig, database *db.DB) *Server {
	if cfg.JWT.Secret == "" {
		zap.L().Fatal("jwt.secret is required")
	}
	secrets, err := secret.NewBox(cfg.Encryption.Key)
	if err != nil {
		zap.L().Fatal("invalid encryption.key", zap.Error(err))
	}
	pool := database.Pool()
	appRepo := app.NewRepository(pool)
	smtpRepo := app.NewSMTPRepository(pool)
	smtpStore := app.NewSMTPStore(appRepo, smtpRepo, secrets)
	appSvc := app.NewServiceWithDeps(appRepo, smtpStore, secrets)
	userRepo := users.NewUserRepository(pool)
	userSvc := users.NewService(userRepo)
	challengeSvc := challenge.NewService(challenge.NewRepository(pool))
	tokenSvc := token.NewService(cfg, pool)
	mailer := mail.NewService(zap.L())
	authSvc := auth.NewService(userRepo, challengeSvc, tokenSvc, mailer, cfg.PublicBaseURL)

	return &Server{
		Logger: zap.L(),
		Config: cfg,
		db:     database,
		apps:   appSvc,
		smtp:   smtpStore,
		auth:   authSvc,
		tokens: tokenSvc,
		users:  userSvc,
	}
}

func (srv *Server) Run() {
	srv.setupRouter()
	addr := srv.Config.App.PORT
	if addr != "" && !strings.Contains(addr, ":") {
		addr = ":" + addr
	}
	srv.server = &http.Server{
		Handler:      srv.Router,
		WriteTimeout: 10 * time.Second,
		ReadTimeout:  15 * time.Second,
		Addr:         addr,
	}
	go func() {
		if err := srv.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			srv.Logger.Error("Error while starting server", zap.Error(err))
		}
	}()
	srv.Logger.Info("server is started", zap.String("addr", srv.server.Addr))
}

func (srv *Server) setupMiddlewares(handler http.Handler) http.Handler {
	handler = loggingMiddleware(handler)
	handler = httpx.RequestID(handler)
	return handler
}

func (srv *Server) setupRouter() {
	srv.mux = http.NewServeMux()
	srv.setupDocsRoutes()
	srv.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})
	srv.publicRoute(srv.mux)
	srv.privateRoute(srv.mux)
	srv.adminRoute(srv.mux)
	srv.Router = srv.setupMiddlewares(srv.mux)
}

func (srv *Server) Close(ctx context.Context) {
	if srv.server != nil {
		_ = srv.server.Shutdown(ctx)
	}
	srv.Logger.Info("Shutting down server")
}

func (srv *Server) logInternalError(r *http.Request, err error) {
	fields := []zap.Field{
		zap.Error(err),
		zap.String("method", r.Method),
		zap.String("path", r.URL.Path),
		zap.String("request_id", httpx.RequestIDFrom(r.Context())),
	}
	zap.L().Error("internal error", fields...)
}

func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		before, _, _ := strings.Cut(forwarded, ",")
		return strings.TrimSpace(before)
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
