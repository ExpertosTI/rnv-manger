package billing

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

type overdueRow struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Email        *string `json:"email,omitempty"`
	Amount       float64 `json:"amount"`
	PaymentDay   int     `json:"paymentDay"`
	PaymentMonth int     `json:"paymentMonth"`
	BillingCycle string  `json:"billingCycle"`
	DaysLate     int     `json:"daysLate"`
	HasEmail     bool    `json:"hasEmail"`
}

func Overdue(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		isCollaborator := role == "affiliate" || role == "collaborator"

		now := time.Now()
		var clients []models.Client
		query := db.Where("is_active = true")
		if isCollaborator {
			query = query.Where("affiliate_id = ?", currentUserID)
		}
		query.Find(&clients)

		rows := make([]overdueRow, 0)
		for _, cl := range clients {
			overdue, daysLate, amount := serviceslayer.ClientOverdueInfo(db, cl, now)
			if !overdue {
				continue
			}
			rows = append(rows, overdueRow{
				ID: cl.ID, Name: cl.Name, Email: cl.Email,
				Amount: amount, PaymentDay: cl.PaymentDay, PaymentMonth: cl.PaymentMonth,
				BillingCycle: serviceslayer.ClientBillingCycle(cl),
				DaysLate: daysLate,
				HasEmail: cl.Email != nil && *cl.Email != "",
			})
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "data": rows, "count": len(rows)})
	}
}

type remindRequest struct {
	ClientID string `json:"clientId"`
	All      bool   `json:"all"`
	Approved bool   `json:"approved"` // la persona vio la pregunta y dijo que sí
}

func Remind(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		isCollaborator := role == "affiliate" || role == "collaborator"

		var req remindRequest
		_ = c.ShouldBindJSON(&req)
		if !req.Approved {
			c.JSON(http.StatusConflict, gin.H{"success": false, "needConfirm": true,
				"error": "No se envió nada: primero hay que aprobar el recordatorio. Si no ve la pregunta, recargue la página."})
			return
		}
		now := time.Now()

		var targets []models.Client
		if isCollaborator {
			if req.All {
				db.Where("is_active = true AND affiliate_id = ?", currentUserID).Find(&targets)
			} else if req.ClientID != "" {
				var cl models.Client
				if err := db.Where("id = ? AND affiliate_id = ?", req.ClientID, currentUserID).First(&cl).Error; err != nil {
					c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente no encontrado en tu cartera"})
					return
				}
				targets = []models.Client{cl}
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "clientId o all requerido"})
				return
			}
		} else {
			if req.All {
				db.Where("is_active = true").Find(&targets)
			} else if req.ClientID != "" {
				var cl models.Client
				if err := db.First(&cl, "id = ?", req.ClientID).Error; err != nil {
					c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente no encontrado"})
					return
				}
				targets = []models.Client{cl}
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "clientId o all requerido"})
				return
			}
		}

		sent, skipped, failed := 0, 0, 0
		var errors []string
		for _, cl := range targets {
			overdue, daysLate, amount := serviceslayer.ClientOverdueInfo(db, cl, now)
			if !overdue || amount <= 0 {
				skipped++
				continue
			}
			if cl.Email == nil || *cl.Email == "" {
				skipped++
				continue
			}
			if err := serviceslayer.SendOverdueInvoiceEmail(db, cfg, cl, amount, daysLate); err != nil {
				failed++
				errors = append(errors, cl.Name+": "+err.Error())
				continue
			}
			serviceslayer.CreateNotification(db, "info", "Email de mora enviado",
				"Recordatorio manual a "+*cl.Email, models.JSON{
					"clientId": cl.ID, "type": "overdue_email", "daysLate": daysLate, "manual": true,
				})
			sent++
		}

		c.JSON(http.StatusOK, gin.H{
			"success": failed == 0,
			"sent":    sent,
			"skipped": skipped,
			"failed":  failed,
			"errors":  errors,
		})
	}
}
