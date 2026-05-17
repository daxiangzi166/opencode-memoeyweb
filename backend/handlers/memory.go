package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"memory-server/errors"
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
	projectOK, globalOK := h.store.Ping()

	dbStatus := map[string]string{
		"project": "disconnected",
		"global":  "disconnected",
	}
	healthy := true

	if projectOK {
		dbStatus["project"] = "connected"
	} else {
		healthy = false
	}
	if globalOK {
		dbStatus["global"] = "connected"
	} else {
		healthy = false
	}

	status := "healthy"
	if !healthy {
		status = "degraded"
	}

	code := http.StatusOK
	if !healthy {
		code = http.StatusServiceUnavailable
	}

	c.JSON(code, gin.H{
		"status":    status,
		"databases": dbStatus,
		"time":      time.Now().UTC(),
	})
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
		errors.BadRequest(err.Error()).WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	if req.Content == "" {
		errors.Validation("content is required").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}
	if len(req.Content) > 10000 {
		errors.Validation("content exceeds maximum length of 10000 characters").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	if req.Scope == "" {
		req.Scope = "project"
	}
	if req.Scope != "project" && req.Scope != "global" {
		errors.Validation("scope must be 'project' or 'global'").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	for _, tag := range req.Tags {
		if len(tag) > 100 {
			errors.Validation("tag exceeds maximum length of 100 characters").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
			return
		}
	}

	tagsJSON, _ := json.Marshal(req.Tags)

	m := &storage.Memory{
		ID:          uuid.New().String(),
		Content:     req.Content,
		Tags:        string(tagsJSON),
		Scope:       req.Scope,
		ProjectPath: req.ProjectPath,
	}

	if err := h.store.Create(m); err != nil {
		errors.Respond(c, err)
		return
	}

	c.JSON(http.StatusCreated, m)
}

func (h *MemoryHandler) GetMemory(c *gin.Context) {
	id := c.Param("id")
	m, err := h.store.Get(id)
	if err != nil {
		errors.NotFound("memory not found").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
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
		errors.BadRequest(err.Error()).WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	if req.Limit <= 0 || req.Limit > 100 {
		req.Limit = 50
	}
	if req.Offset < 0 {
		req.Offset = 0
	}
	for _, tag := range req.Tags {
		if len(tag) > 100 {
			errors.Validation("tag filter exceeds maximum length").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
			return
		}
	}

	memories, total, err := h.store.List(req.Scope, req.Search, req.Tags, req.Limit, req.Offset)
	if err != nil {
		errors.Respond(c, err)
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
		errors.BadRequest(err.Error()).WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	if req.Content != "" && len(req.Content) > 10000 {
		errors.Validation("content exceeds maximum length of 10000 characters").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	m, err := h.store.Get(id)
	if err != nil {
		errors.NotFound("memory not found").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	if req.Content != "" {
		m.Content = req.Content
	}
	if req.Tags != nil {
		tagsJSON, _ := json.Marshal(req.Tags)
		m.Tags = string(tagsJSON)
	}
	if req.Scope != "" {
		if req.Scope != "project" && req.Scope != "global" {
			errors.Validation("scope must be 'project' or 'global'").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
			return
		}
		m.Scope = req.Scope
	}
	if req.ProjectPath != "" {
		m.ProjectPath = req.ProjectPath
	}

	if err := h.store.Update(m); err != nil {
		errors.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, m)
}

func (h *MemoryHandler) DeleteMemory(c *gin.Context) {
	id := c.Param("id")
	if err := h.store.Delete(id); err != nil {
		if err == sql.ErrNoRows {
			errors.NotFound("memory not found").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
			return
		}
		errors.Respond(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "deleted"})
}

func formatMemoryMarkdown(m *storage.Memory) string {
	tags := storage.ParseTags(m.Tags)
	tagStr := strings.Join(tags, ", ")
	return fmt.Sprintf(`---
id: %s
created: %s
updated: %s
scope: %s
tags: [%s]
---

%s
`, m.ID, m.CreatedAt.Format(time.RFC3339), m.UpdatedAt.Format(time.RFC3339),
		m.Scope, tagStr, m.Content)
}

func (h *MemoryHandler) ExportMemory(c *gin.Context) {
	id := c.Param("id")
	m, err := h.store.Get(id)
	if err != nil {
		errors.NotFound("memory not found").WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	content := formatMemoryMarkdown(m)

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
			errors.Respond(c, err)
			return
		}
		memories = append(memories, projectMems...)
	}
	if scope == "all" || scope == "global" {
		globalMems, err := h.store.GetAll("global")
		if err != nil {
			errors.Respond(c, err)
			return
		}
		memories = append(memories, globalMems...)
	}

	var sb strings.Builder
	for _, m := range memories {
		sb.WriteString(formatMemoryMarkdown(&m))
		sb.WriteString("\n")
	}

	c.Header("Content-Type", "text/markdown; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="memories-export.md"`)
	c.String(http.StatusOK, sb.String())
}
