package main

import (
	"context"
	"crypto/subtle"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"memory-server/backup"
	"memory-server/errors"
	"memory-server/handlers"
	"memory-server/middleware"
	"memory-server/storage"

	"github.com/gin-gonic/gin"
)

var (
	Version   = "dev"
	GitCommit = "unknown"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-v") {
		fmt.Printf("memory-server %s (%s)\n", Version, GitCommit)
		os.Exit(0)
	}

	port := flag.String("port", "3847", "Port to listen on")
	dbPath := flag.String("db", "", "Path to SQLite database file")
	globalDB := flag.String("global-db", "", "Path to global SQLite database file")
	staticDir := flag.String("static", "web", "Path to static web files")
	authToken := flag.String("auth-token", "", "Bearer token for API authentication (empty = disabled)")
	rateLimit := flag.Int("rate-limit", 60, "Max API requests per minute per IP (0 = disabled)")
	backupDir := flag.String("backup-dir", "", "Backup directory (default: <db-dir>/backups)")
	backupInterval := flag.Duration("backup-interval", 168*time.Hour, "Backup interval, e.g. 168h for weekly")
	flag.Parse()

	if *dbPath == "" {
		home, _ := os.UserHomeDir()
		*dbPath = filepath.Join(home, ".config", "opencode", "memories", "project.db")
	}
	if *globalDB == "" {
		home, _ := os.UserHomeDir()
		*globalDB = filepath.Join(home, ".config", "opencode", "memories", "global.db")
	}
	if *backupDir == "" {
		*backupDir = filepath.Join(filepath.Dir(*dbPath), "backups")
	}

	if err := os.MkdirAll(filepath.Dir(*dbPath), 0755); err != nil {
		log.Fatalf("Failed to create project db directory: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(*globalDB), 0755); err != nil {
		log.Fatalf("Failed to create global db directory: %v", err)
	}

	store := storage.NewSQLiteStore(*dbPath, *globalDB)
	if err := store.Init(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	pc, gc, err := storage.MigrateAll(store)
	if err != nil {
		log.Printf("[WARN] tag migration: %v", err)
	} else if pc+gc > 0 {
		log.Printf("[INFO] migrated %d project + %d global legacy tags to JSON", pc, gc)
	}

	if result, err := backup.DoBackup(*dbPath, *globalDB, *backupDir, *backupInterval); err != nil {
		log.Printf("[WARN] backup check: %v", err)
	} else if result.ProjectOK || result.GlobalOK {
		log.Printf("[INFO] backup complete in %s (project=%v global=%v)", result.Duration, result.ProjectOK, result.GlobalOK)
	}
	if *rateLimit > 0 {
		log.Printf("Rate limit: %d req/min per IP", *rateLimit)
	}
	if *backupInterval > 0 {
		log.Printf("Backup interval: %s, dir: %s", *backupInterval, *backupDir)
	}

	memHandler := handlers.NewMemoryHandler(store)
	bkHandler := handlers.NewBackupHandler(*dbPath, *globalDB, *backupDir, *backupInterval)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	r.Use(middleware.RecoveryHandler())
	r.Use(middleware.CORSMiddleware())
	r.Use(errors.RequestIDMiddleware())
	r.Use(gin.LoggerWithWriter(log.Writer()))

	var limiter *middleware.RateLimiter
	if *rateLimit > 0 {
		limiter = middleware.NewRateLimiter(*rateLimit, time.Minute)
		r.Use(limiter.Handler())
	}

	if *authToken != "" {
		token := *authToken
		r.Use(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				auth := c.GetHeader("Authorization")
				expected := "Bearer " + token
				if subtle.ConstantTimeCompare([]byte(auth), []byte(expected)) != 1 {
					errors.New(http.StatusUnauthorized, "unauthorized").
						WithRequestID(errors.MustGetRequestID(c)).Respond(c)
					c.Abort()
					return
				}
			}
			c.Next()
		})
		log.Println("API authentication is enabled")
	}

	r.GET("/health", memHandler.HealthCheck)

	api := r.Group("/api")
	{
		api.POST("/backup", bkHandler.TriggerBackup)
		api.POST("/memories", memHandler.CreateMemory)
		api.GET("/memories", memHandler.ListMemories)
		api.GET("/memories/:id", memHandler.GetMemory)
		api.PUT("/memories/:id", memHandler.UpdateMemory)
		api.DELETE("/memories/:id", memHandler.DeleteMemory)

		api.GET("/export/:id", memHandler.ExportMemory)
		api.GET("/export", memHandler.ExportAll)
	}

	r.Static("/static", *staticDir)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			errors.New(http.StatusNotFound, "endpoint not found").
				WithRequestID(errors.MustGetRequestID(c)).Respond(c)
			return
		}
		c.File(filepath.Join(*staticDir, "index.html"))
	})

	srv := &http.Server{
		Addr:    ":" + *port,
		Handler: r,
	}

	go func() {
		log.Printf("Memory server starting on :%s", *port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	if limiter != nil {
		limiter.Stop()
	}

	if err := store.Close(); err != nil {
		log.Printf("Error closing database: %v", err)
	}
	fmt.Println("Server exited")
}
