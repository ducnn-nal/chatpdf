package handlers

import (
	"chatpdf/backend/internal/models"
	"chatpdf/backend/internal/services"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type SubscriptionHandler struct {
	authService *services.AuthService
}

func NewSubscriptionHandler(authService *services.AuthService) *SubscriptionHandler {
	return &SubscriptionHandler{authService: authService}
}

// GetStatus returns the current user's plan info.
func (h *SubscriptionHandler) GetStatus(c *gin.Context) {
	userID := c.GetString("userID")
	user, err := h.authService.GetByID(c.Request.Context(), userID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"plan":            user.Plan,
		"plan_expires_at": user.PlanExpiresAt,
	})
}

// Upgrade activates the Plus plan for the authenticated user.
// In production this endpoint would be called by a payment webhook (e.g. Stripe).
// For now it accepts a billing_period ("monthly" | "yearly") and upgrades immediately.
func (h *SubscriptionHandler) Upgrade(c *gin.Context) {
	userID := c.GetString("userID")

	var body struct {
		BillingPeriod string `json:"billing_period"` // "monthly" | "yearly"
	}
	if err := c.ShouldBindJSON(&body); err != nil || (body.BillingPeriod != "monthly" && body.BillingPeriod != "yearly") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "billing_period must be 'monthly' or 'yearly'"})
		return
	}

	var expiresAt time.Time
	if body.BillingPeriod == "yearly" {
		expiresAt = time.Now().AddDate(1, 0, 0)
	} else {
		expiresAt = time.Now().AddDate(0, 1, 0)
	}

	if err := h.authService.SetUserPlan(c.Request.Context(), userID, models.PlanPlus, &expiresAt); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to upgrade plan"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"plan":            models.PlanPlus,
		"plan_expires_at": expiresAt,
	})
}

// Cancel downgrades the user back to free plan.
func (h *SubscriptionHandler) Cancel(c *gin.Context) {
	userID := c.GetString("userID")
	if err := h.authService.SetUserPlan(c.Request.Context(), userID, models.PlanFree, nil); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to cancel plan"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"plan": models.PlanFree})
}
