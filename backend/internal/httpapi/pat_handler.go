package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/Jellyzzzz/GitNova/backend/internal/identity"
	"github.com/Jellyzzzz/GitNova/backend/internal/pat"
	"github.com/gin-gonic/gin"
)

type PATHandler struct{ service *pat.Service }

func NewPATHandler(s *pat.Service) *PATHandler { return &PATHandler{service: s} }

func MountPATRoutes(r *gin.Engine, service *pat.Service, login *identity.LoginService, secureCookie bool) {
	h := NewPATHandler(service)
	group := r.Group("/api/auth/tokens")
	group.Use(NewLoginHandler(login, secureCookie).RequireAuth())
	group.POST("", h.Create)
	group.GET("", h.List)
	group.DELETE("/:id", h.Revoke)
}

type createPATRequest struct {
	Name  string    `json:"name"`
	Scope pat.Scope `json:"scope"`
}

func (h *PATHandler) Create(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var req createPATRequest
	if decoder.Decode(&req) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_request"})
		return
	}
	auth := getAuthenticated(c)
	record, secret, err := h.service.Create(c.Request.Context(), auth.User.ID, req.Name, req.Scope)
	switch {
	case errors.Is(err, pat.ErrInvalidInput):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_pat_input"})
	case errors.Is(err, identity.ErrUnauthenticated):
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
	case err != nil:
		log.Printf("create PAT: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "pat_unavailable"})
	default:
		c.JSON(http.StatusCreated, gin.H{"token": secret, "credential": record})
	}
}

func (h *PATHandler) List(c *gin.Context) {
	auth := getAuthenticated(c)
	records, err := h.service.List(c.Request.Context(), auth.User.ID)
	if err != nil {
		log.Printf("list PATs: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "pat_unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"tokens": records})
}

func (h *PATHandler) Revoke(c *gin.Context) {
	auth := getAuthenticated(c)
	err := h.service.Revoke(c.Request.Context(), auth.User.ID, c.Param("id"))
	switch {
	case errors.Is(err, pat.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "pat_not_found"})
	case err != nil:
		log.Printf("revoke PAT: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "pat_unavailable"})
	default:
		c.Status(http.StatusNoContent)
	}
}
