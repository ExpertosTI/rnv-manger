package clients

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/middleware"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

// ListCharges: GET /clients/:id/charges
func ListCharges(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		clientID := c.Param("id")

		var client models.Client
		if err := db.First(&client, "id = ?", clientID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente no encontrado"})
			return
		}

		// Strict Scoping: Affiliates can ONLY see charges of their assigned clients
		if (role == "affiliate" || role == "collaborator") && (client.AffiliateID == nil || *client.AffiliateID != currentUserID) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "No tienes acceso a los cobros de este cliente"})
			return
		}

		var charges []models.ClientCharge
		if err := db.Where("client_id = ?", clientID).Order("created_at desc").Find(&charges).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "data": charges})
	}
}

// CreateCharge: POST /clients/:id/charges
func CreateCharge(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		clientID := c.Param("id")

		var client models.Client
		if err := db.First(&client, "id = ?", clientID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente no encontrado"})
			return
		}

		// Strict Scoping: Affiliates can ONLY create charges for their assigned clients
		if (role == "affiliate" || role == "collaborator") && (client.AffiliateID == nil || *client.AffiliateID != currentUserID) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "No tienes permisos para agregar cobros a este cliente"})
			return
		}

		var charge models.ClientCharge
		if err := c.ShouldBindJSON(&charge); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
			return
		}

		charge.ClientID = clientID
		if strings.TrimSpace(charge.Concepto) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "El concepto es obligatorio"})
			return
		}

		if charge.Moneda == "" {
			charge.Moneda = "DOP"
		}
		if charge.Ciclo == "" {
			charge.Ciclo = "mensual"
		}
		if charge.DiaCobro < 1 || charge.DiaCobro > 28 {
			charge.DiaCobro = 1
		}
		if charge.MetodoPago == "" {
			charge.MetodoPago = "transferencia"
		}

		// Auto-calculate Renace portion if not explicitly provided
		if charge.MontoRenace == 0 && charge.Monto > 0 && charge.MontoColaborador >= 0 {
			rem := charge.Monto - charge.MontoColaborador
			if rem > 0 {
				charge.MontoRenace = rem
			}
		}

		if err := db.Create(&charge).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}

		userID := middleware.GetUserID(c)
		ip := middleware.GetClientIP(c)
		serviceslayer.LogAudit(db, "CREATE", "client_charge", "Cobro creado para "+client.Name+": "+charge.Concepto,
			models.JSON{"clientId": clientID, "chargeId": charge.ID, "monto": charge.Monto, "moneda": charge.Moneda}, ip, userID)

		c.JSON(http.StatusCreated, gin.H{"success": true, "data": charge})
	}
}

// GetCharge: GET /charges/:id
func GetCharge(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		id := c.Param("id")

		var charge models.ClientCharge
		if err := db.First(&charge, "id = ?", id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cobro no encontrado"})
			return
		}

		var client models.Client
		if err := db.First(&client, "id = ?", charge.ClientID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente asociado no encontrado"})
			return
		}

		if (role == "affiliate" || role == "collaborator") && (client.AffiliateID == nil || *client.AffiliateID != currentUserID) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "No tienes acceso a este cobro"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"success": true, "data": charge})
	}
}

// UpdateCharge: PUT /charges/:id
func UpdateCharge(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		id := c.Param("id")

		var existing models.ClientCharge
		if err := db.First(&existing, "id = ?", id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cobro no encontrado"})
			return
		}

		var client models.Client
		if err := db.First(&client, "id = ?", existing.ClientID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente asociado no encontrado"})
			return
		}

		if (role == "affiliate" || role == "collaborator") && (client.AffiliateID == nil || *client.AffiliateID != currentUserID) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "No tienes permisos para modificar este cobro"})
			return
		}

		var updated models.ClientCharge
		if err := c.ShouldBindJSON(&updated); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
			return
		}

		updated.ID = existing.ID
		updated.ClientID = existing.ClientID
		if strings.TrimSpace(updated.Concepto) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "El concepto es obligatorio"})
			return
		}
		if updated.DiaCobro < 1 || updated.DiaCobro > 28 {
			updated.DiaCobro = 1
		}
		if updated.Moneda == "" {
			updated.Moneda = existing.Moneda
		}
		if updated.Ciclo == "" {
			updated.Ciclo = existing.Ciclo
		}
		if updated.MetodoPago == "" {
			updated.MetodoPago = existing.MetodoPago
		}

		if err := db.Save(&updated).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}

		userID := middleware.GetUserID(c)
		ip := middleware.GetClientIP(c)
		serviceslayer.LogAudit(db, "UPDATE", "client_charge", "Cobro actualizado para "+client.Name+": "+updated.Concepto,
			models.JSON{"clientId": client.ID, "chargeId": id, "monto": updated.Monto}, ip, userID)

		c.JSON(http.StatusOK, gin.H{"success": true, "data": updated})
	}
}

// DeleteCharge: DELETE /charges/:id
func DeleteCharge(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		currentUserID, role := getEffectiveUser(c, db)
		id := c.Param("id")

		var charge models.ClientCharge
		if err := db.First(&charge, "id = ?", id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cobro no encontrado"})
			return
		}

		var client models.Client
		if err := db.First(&client, "id = ?", charge.ClientID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"success": false, "error": "Cliente asociado no encontrado"})
			return
		}

		if (role == "affiliate" || role == "collaborator") && (client.AffiliateID == nil || *client.AffiliateID != currentUserID) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "No tienes permisos para eliminar este cobro"})
			return
		}

		if err := db.Delete(&charge).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}

		userID := middleware.GetUserID(c)
		ip := middleware.GetClientIP(c)
		serviceslayer.LogAudit(db, "DELETE", "client_charge", "Cobro eliminado para "+client.Name+": "+charge.Concepto,
			models.JSON{"clientId": client.ID, "chargeId": id}, ip, userID)

		c.JSON(http.StatusOK, gin.H{"success": true, "message": "Cobro eliminado correctamente"})
	}
}
