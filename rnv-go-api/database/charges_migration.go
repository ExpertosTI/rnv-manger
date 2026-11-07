package database

import (
	"fmt"
	"log"
	"strings"

	"github.com/renace/rnv-go-api/models"
	"gorm.io/gorm"
)

func MigrateAndSeedCharges(db *gorm.DB) {
	// 1. Explicit SQL to ensure table exists without touching existing tables/columns
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS client_charges (
		id TEXT PRIMARY KEY,
		client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
		concepto TEXT NOT NULL,
		monto NUMERIC NOT NULL DEFAULT 0,
		moneda TEXT NOT NULL DEFAULT 'DOP',
		ciclo TEXT NOT NULL DEFAULT 'mensual',
		dia_cobro INTEGER NOT NULL DEFAULT 1,
		meses TEXT NOT NULL DEFAULT '',
		metodo_pago TEXT NOT NULL DEFAULT 'transferencia',
		monto_colaborador NUMERIC NOT NULL DEFAULT 0,
		monto_renace NUMERIC NOT NULL DEFAULT 0,
		activo BOOLEAN NOT NULL DEFAULT TRUE,
		notas TEXT,
		created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
		updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_client_charges_client_id ON client_charges(client_id);
	`
	if err := db.Exec(createTableSQL).Error; err != nil {
		log.Printf("[DB] Warning executing createTableSQL for client_charges: %v", err)
	}

	// 2. Data seeding: for every existing client, create their initial charge if not already created
	var clients []models.Client
	if err := db.Find(&clients).Error; err != nil {
		log.Printf("[DB] Error fetching clients for charges migration: %v", err)
		return
	}

	seededCount := 0
	for _, client := range clients {
		var existingCount int64
		db.Model(&models.ClientCharge{}).Where("client_id = ?", client.ID).Count(&existingCount)
		if existingCount > 0 {
			continue
		}

		ciclo := "mensual"
		monto := client.MonthlyFee
		meses := ""

		if strings.ToLower(client.BillingCycle) == "annual" {
			ciclo = "anual"
			if client.AnnualFee > 0 {
				monto = client.AnnualFee
			} else if client.MonthlyFee > 0 {
				monto = client.MonthlyFee * 12
			}
			if client.PaymentMonth > 0 {
				meses = fmt.Sprintf("%d", client.PaymentMonth)
			}
		}

		moneda := "USD"
		if strings.ToUpper(client.Currency) == "DOP" {
			moneda = "DOP"
		}

		diaCobro := client.PaymentDay
		if diaCobro < 1 || diaCobro > 28 {
			diaCobro = 1
		}

		montoColab := client.MonthlyFeeCollaborator
		montoRenace := monto - montoColab
		if montoRenace < 0 {
			montoRenace = 0
		}

		concepto := "Cuota de servicio " + ciclo
		charge := models.ClientCharge{
			ClientID:         client.ID,
			Concepto:         concepto,
			Monto:            monto,
			Moneda:           moneda,
			Ciclo:            ciclo,
			DiaCobro:         diaCobro,
			Meses:            meses,
			MetodoPago:       "transferencia",
			MontoColaborador: montoColab,
			MontoRenace:      montoRenace,
			Activo:           client.IsActive,
			Notas:            nil,
		}

		if err := db.Create(&charge).Error; err == nil {
			seededCount++
		}
	}
	if seededCount > 0 {
		log.Printf("[DB] Initialized charges for %d clients", seededCount)
	}

	// 3. Special rule: Rey Plaza and Racing40 - add second charge of RD$12,000 semestral
	targetClientIDs := []string{
		"rnv-503dac6972c97176b5baced55c038782", // Rey Plaza
		"rnv-5f240a668bd2a9a7f279eb34b8003a13", // Racing40
	}

	notasSinConfirmar := "meses sin confirmar"
	for _, cid := range targetClientIDs {
		var c models.Client
		if err := db.First(&c, "id = ?", cid).Error; err != nil {
			continue
		}

		var semestralCount int64
		db.Model(&models.ClientCharge{}).Where("client_id = ? AND ciclo = 'semestral' AND monto = 12000", c.ID).Count(&semestralCount)
		if semestralCount == 0 {
			secondCharge := models.ClientCharge{
				ClientID:         c.ID,
				Concepto:         "Servicio semestral",
				Monto:            12000,
				Moneda:           "DOP",
				Ciclo:            "semestral",
				DiaCobro:         28,
				Meses:            "",
				MetodoPago:       "transferencia",
				MontoColaborador: 0,
				MontoRenace:      12000,
				Activo:           true,
				Notas:            &notasSinConfirmar,
			}
			if err := db.Create(&secondCharge).Error; err == nil {
				log.Printf("[DB] Created second semestral charge of RD$12,000 for client: %s (%s)", c.Name, c.ID)
			}
		}
	}
}
