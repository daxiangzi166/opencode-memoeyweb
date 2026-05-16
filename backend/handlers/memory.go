package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"memory-server/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type MemoryHandler struct {
	store storage.Store
}

func NewMemoryHandler(store storage.Store) *MemoryHandler {
	return &MemoryHandler{store: store}
}

func (h *MemoryHandler) HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().UTC()})
}

type CreateMemoryRequest struct {
	Content     string   `json:"content" binding:"required"`
	Tags        []string `json:"tags"`
	Scope       string   `json:"scope"`
	ProjectPath string   `json:"project_path"`
}

func (h *MemoryHandler) CreateMemory(c *gin.Context) {
	var req CreateMemoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Scope == "" {
		req.Scope = "project"
	}
	if req.Scope != "project" && req.Scope != "global" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "scope must be 'project' or 'global'"})
		return
	}

	m := &storage.Memory{
		ID:          uuid.New().String(),
		Content:     req.Content,
		Tags:        strings.Join(req.Tags, ","),
		Scope:       req.Scope,
		ProjectPath: req.ProjectPath,
	}

	if err := h.store.Create(m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, m)
}

func (h *MemoryHandler) GetMemory(c *gin.Context) {
	id := c.Param("id")
	m, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "memory not found"})
		return
	}
	c.JSON(http.StatusOK, m)
}

type ListMemoriesRequest struct {
	Scope  string   `form:"scope"`
	Search string   `form:"search"`
	Tags   []string `form:"tags"`
	Limit  int      `form:"limit"`
	Offset int      `form:"offset"`
}

func (h *MemoryHandler) ListMemories(c *gin.Context) {
	var req ListMemoriesRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 50
	}
	if req.Offset < 0 {
		req.Offset = 0
	}

	memories, total, err := h.store.List(req.Scope, req.Search, req.Tags, req.Limit, req.Offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":  memories,
		"total": total,
	})
}

type UpdateMemoryRequest struct {
	Content     string   `json:"content"`
	Tags        []string `json:"tags"`
	Scope       string   `json:"scope"`
	ProjectPath string   `json:"project_path"`
}

func (h *MemoryHandler) UpdateMemory(c *gin.Context) {
	id := c.Param("id")
	var req UpdateMemoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	m, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "memory not found"})
		return
	}

	if req.Content != "" {
		m.Content = req.Content
	}
	if req.Tags != nil {
		m.Tags = strings.Join(req.Tags, ",")
	}
	if req.Scope != "" {
		if req.Scope != "project" && req.Scope != "global" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "scope must be 'project' or 'global'"})
			return
		}
		m.Scope = req.Scope
	}
	if req.ProjectPath != "" {
		m.ProjectPath = req.ProjectPath
	}

	if err := h.store.Update(m); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, m)
}

func (h *MemoryHandler) DeleteMemory(c *gin.Context) {
	id := c.Param("id")
	if err := h.store.Delete(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

func (h *MemoryHandler) ExportMemory(c *gin.Context) {
	id := c.Param("id")
	m, err := h.store.Get(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "memory not found"})
		return
	}

	content := fmt.Sprintf(`---
id: %s
created: %s
updated: %s
scope: %s
tags: [%s]
---

%s
`, m.ID, m.CreatedAt.Format(time.RFC3339), m.UpdatedAt.Format(time.RFC3339),
		m.Scope, m.Tags, m.Content)

	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="memory-%s.md"`, m.ID[:8]))
	c.String(http.StatusOK, content)
}

func (h *MemoryHandler) ExportAll(c *gin.Context) {
	scope := c.DefaultQuery("scope", "all")

	memories := []storage.Memory{}
	if scope == "all" || scope == "project" {
		projectMems, err := h.store.GetAll("project")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		memories = append(memories, projectMems...)
	}
	if scope == "all" || scope == "global" {
		globalMems, err := h.store.GetAll("global")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		memories = append(memories, globalMems...)
	}

	var sb strings.Builder
	for _, m := range memories {
		sb.WriteString(fmt.Sprintf(`---
id: %s
created: %s
updated: %s
scope: %s
tags: [%s]
---

%s

`, m.ID, m.CreatedAt.Format(time.RFC3339), m.UpdatedAt.Format(time.RFC3339),
			m.Scope, m.Tags, m.Content))
	}

	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="memories-export.md"`)
	c.String(http.StatusOK, sb.String())
}

func parseInt(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return v
}
