package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/pecuno/agentexec/internal/models"
	"github.com/pecuno/agentexec/internal/services"
)

type ExecuteHandler struct {
	Executor *services.Executor
}

func NewExecuteHandler(e *services.Executor) *ExecuteHandler {
	return &ExecuteHandler{Executor: e}
}

func (h *ExecuteHandler) Handle(c *gin.Context) {
	var req models.ExecuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.Executor.Execute(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	status := http.StatusOK
	if resp.Status == models.StatusFailed {
		status = http.StatusBadGateway
	}
	c.JSON(status, resp)
}
