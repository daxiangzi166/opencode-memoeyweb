package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"memory-server/handlers"
	"memory-server/storage"

	"github.com/gin-gonic/gin"
)

func main() {
	port := flag.String("port", "3847", "Port to listen on")
	dbPath := flag.String("db", "", "Path to SQLite database file")
	globalDB := flag.String("global-db", "", "Path to global SQLite database file")
	staticDir := flag.String("static", "web", "Path to static web files")
	flag.Parse()

	if *dbPath == "" {
		home, _ := os.UserHomeDir()
		*dbPath = filepath.Join(home, ".config", "opencode", "memories", "project.db")
	}
	if *globalDB == "" {
		home, _ := os.UserHomeDir()
		*globalDB = filepath.Join(home, ".config", "opencode", "memories", "global.db")
	}

	os.MkdirAll(filepath.Dir(*dbPath), 0755)
	os.MkdirAll(filepath.Dir(*globalDB), 0755)

	store := storage.NewSQLiteStore(*dbPath, *globalDB)
	if err := store.Init(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer store.Close()

	handler := handlers.NewMemoryHandler(store)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())

	api := r.Group("/api")
	{
		api.GET("/health", handler.HealthCheck)

		api.POST("/memories", handler.CreateMemory)
		api.GET("/memories", handler.ListMemories)
		api.GET("/memories/:id", handler.GetMemory)
		api.PUT("/memories/:id", handler.UpdateMemory)
		api.DELETE("/memories/:id", handler.DeleteMemory)

		api.GET("/export/:id", handler.ExportMemory)
		api.GET("/export", handler.ExportAll)
	}

	r.Static("/static", *staticDir)
	r.NoRoute(func(c *gin.Context) {
		c.File(filepath.Join(*staticDir, "index.html"))
	})

	log.Printf("Memory server starting on :%s", *port)
	if err := r.Run(":" + *port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
