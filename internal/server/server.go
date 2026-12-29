package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"

	"github.com/Lev1reG/levireg-core/internal/auth"
	"github.com/Lev1reG/levireg-core/internal/db"
	"github.com/Lev1reG/levireg-core/internal/handler"
	"github.com/Lev1reG/levireg-core/internal/logger"
	"github.com/Lev1reG/levireg-core/internal/storage"
)

// DB is what the server needs from the database; *pgxpool.Pool satisfies it.
type DB interface {
	handler.Pinger
	db.DBTX
}

// origins are the browser origins allowed to call /api/v1 with credentials.
func New(log *zap.Logger, addr string, pool DB, origins []string, buildHookURL string, r2 storage.R2) *http.Server {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// nginx on the same host sets X-Real-IP; trust it only from loopback.
	r.Use(middleware.ClientIPFromHeader("X-Real-IP", "127.0.0.1/32", "::1/128"))
	r.Use(logger.RequestLogger(log))
	r.Use(logger.Recoverer) // inside RequestLogger so panics get request_id

	// Outside /api/v1 on purpose: probes must not inherit API middleware
	// such as auth or rate limiting.
	r.Get("/healthz", handler.Healthz)
	r.Get("/readyz", handler.Readyz(pool))

	// Also outside /api/v1: the spec is not an enveloped API response.
	r.Get("/docs", handler.Docs)
	r.Get("/openapi.yaml", handler.OpenAPI)

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(handler.Origins(origins))
		q := db.New(pool)
		a := handler.Auth{Q: q, Sessions: auth.Sessions{Q: q}}
		r.Route("/auth", func(r chi.Router) {
			r.With(handler.RateLimit(5)).Post("/login", a.Login)
			r.With(handler.RateLimit(3)).Post("/register", a.Register)
			r.Group(func(r chi.Router) {
				r.Use(a.Require)
				r.Post("/logout", a.Logout)
				r.Get("/me", a.Me)
			})
		})
		c := handler.NewContent(q)
		r.Get("/content", c.Get)
		r.Get("/content/work-experiences", c.ListWorkExperiences)
		r.Get("/content/education", c.ListEducation)
		r.Get("/content/projects", c.ListProjects)
		r.Get("/content/journey", c.ListJourney)
		r.Get("/content/blogs", c.ListBlogs)
		r.Group(func(r chi.Router) {
			r.Use(a.Require, handler.RequireSuperadmin)
			r.Get("/content/publish", handler.PublishStatus(q))
			r.Post("/content/publish", handler.Publish(q, buildHookURL))
			r.Put("/content/hero", c.ReplaceHero)
			r.Get("/content/blogs/manage", c.ListManagedBlogs)
			r.Get("/content/blogs/{id}", c.GetBlog)
			r.Post("/content/blogs", c.CreateBlog)
			r.Patch("/content/blogs/{id}", c.UpdateBlog)
			r.Delete("/content/blogs/{id}", c.DeleteBlog)
			r.Post("/content/{collection}", c.Create)
			r.Put("/content/{collection}/order", c.Reorder)
			r.Patch("/content/{collection}/{id}", c.Update)
			r.Delete("/content/{collection}/{id}", c.Delete)
		})
		r.Route("/budget", func(r chi.Router) {
			b := handler.Budget{Q: q}
			r.Use(a.Require)
			r.Get("/categories", b.ListCategories)
			r.Post("/categories", b.CreateCategory)
			r.Patch("/categories/{id}", b.UpdateCategory)
			r.Delete("/categories/{id}", b.DeleteCategory)
			r.Get("/wallets", b.ListWallets)
			r.Post("/wallets", b.CreateWallet)
			r.Patch("/wallets/{id}", b.UpdateWallet)
			r.Delete("/wallets/{id}", b.DeleteWallet)
			r.Get("/summary", b.MonthlySummary)
			r.Get("/transactions", b.ListTransactions)
			r.Post("/transactions", b.CreateTransaction)
			r.Patch("/transactions/{id}", b.UpdateTransaction)
			r.Delete("/transactions/{id}", b.DeleteTransaction)
		})
		r.Group(func(r chi.Router) {
			r.Use(a.Require, handler.RequireSuperadmin)
			r.Post("/attachments", handler.UploadAttachment(q, r2))
			r.Post("/users", a.CreateUser)
			r.Get("/users", a.ListUsers)
			r.Post("/users/{username}/approve", a.Approve)
			r.Post("/users/{username}/reject", a.Reject)
		})
	})

	return &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
