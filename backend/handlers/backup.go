package handlers

import (
	"net/http"
	"time"

	"memory-server/backup"
	"memory-server/errors"

	"github.com/gin-gonic/gin"
)

type BackupHandler struct {
	projectPath string
	globalPath  string
	backupDir   string
	interval    time.Duration
}

func NewBackupHandler(projectPath, globalPath, backupDir string, interval time.Duration) *BackupHandler {
	return &BackupHandler{
		projectPath: projectPath,
		globalPath:  globalPath,
		backupDir:   backupDir,
		interval:    interval,
	}
}

func (h *BackupHandler) TriggerBackup(c *gin.Context) {
	result, err := backup.DoBackup(h.projectPath, h.globalPath, h.backupDir, h.interval)
	if err != nil {
		errors.Internal(err.Error()).WithRequestID(errors.MustGetRequestID(c)).Respond(c)
		return
	}

	c.JSON(http.StatusOK, result)
}
