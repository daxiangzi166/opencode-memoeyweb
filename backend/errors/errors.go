package errors

import (
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type APIError struct {
	Code      int       `json:"-"`
	Message   string    `json:"message"`
	Details   string    `json:"details,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

func (e *APIError) Error() string {
	return e.Message
}

func New(code int, message string) *APIError {
	return &APIError{
		Code:      code,
		Message:   message,
		Timestamp: time.Now().UTC(),
	}
}

func Newf(code int, format string, args ...interface{}) *APIError {
	return New(code, fmt.Sprintf(format, args...))
}

func BadRequest(message string) *APIError {
	return New(http.StatusBadRequest, message)
}

func NotFound(message string) *APIError {
	return New(http.StatusNotFound, message)
}

func Internal(message string) *APIError {
	return New(http.StatusInternalServerError, message)
}

func Unauthorized(message string) *APIError {
	return New(http.StatusUnauthorized, message)
}

func RateLimited() *APIError {
	return New(http.StatusTooManyRequests, "rate limit exceeded, try again later")
}

func Validation(details string) *APIError {
	e := New(http.StatusBadRequest, "validation failed")
	e.Details = details
	return e
}

func (e *APIError) WithDetails(details string) *APIError {
	e.Details = details
	return e
}

func (e *APIError) WithRequestID(id string) *APIError {
	e.RequestID = id
	return e
}

func (e *APIError) Respond(c *gin.Context) {
	if e.Code >= 500 {
		log.Printf("[ERROR] request_id=%s method=%s path=%s code=%d message=%s details=%s",
			e.RequestID, c.Request.Method, c.Request.URL.Path, e.Code, e.Message, e.Details)
	}
	c.JSON(e.Code, e)
}

func Respond(c *gin.Context, err error) {
	if apiErr, ok := err.(*APIError); ok {
		apiErr.Respond(c)
		return
	}
	rid := getRequestID(c)
	log.Printf("[ERROR] request_id=%s method=%s path=%s error=%v", rid, c.Request.Method, c.Request.URL.Path, err)
	c.JSON(http.StatusInternalServerError, &APIError{
		Message:   "internal server error",
		RequestID: rid,
		Timestamp: time.Now().UTC(),
	})
}

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = uuid.New().String()
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

func getRequestID(c *gin.Context) string {
	if id, exists := c.Get("request_id"); exists {
		if s, ok := id.(string); ok {
			return s
		}
	}
	return ""
}

func MustGetRequestID(c *gin.Context) string {
	return getRequestID(c)
}
