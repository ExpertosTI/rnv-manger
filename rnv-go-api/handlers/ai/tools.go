package ai

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

type toolExecutor struct {
	db     *gorm.DB
	cfg    *config.Config
	odoo   *serviceslayer.OdooClient
	odooOK bool

	external bool // pedido llegado por WhatsApp
	aprobado bool // una persona pulsó Confirmar
}

type executedFunction struct {
	Name   string      `json:"name"`
	Args   interface{} `json:"args,omitempty"`
	Result interface{} `json:"result"`
}

func newToolExecutor(db *gorm.DB, cfg *config.Config) *toolExecutor {
	te := &toolExecutor{db: db, cfg: cfg}
	client, err := serviceslayer.NewOdooClient(db, cfg)
	if err == nil {
		te.odoo = client
		te.odooOK = true
	}
	return te
}

func (te *toolExecutor) execute(name string, args map[string]interface{}) executedFunction {
	result := executedFunction{Name: name, Args: args}
	if cambian[name] && !preguntanSolas[name] && !te.aprobado {
		result.Result = te.frena(name, args)
		return result
	}

	switch name {
	case "odoo_test_connection":
		result.Result = te.odooTest()
	case "odoo_search_products":
		result.Result = te.odooSearchProducts(args)
	case "odoo_get_product":
		result.Result = te.odooGetProduct(args)
	case "odoo_create_product":
		result.Result = te.odooCreateProduct(args)
	case "odoo_update_product":
		result.Result = te.odooUpdateProduct(args)
	case "odoo_search_partners":
		result.Result = te.odooSearchPartners(args)
	case "odoo_list_categories":
		result.Result = te.odooListCategories(args)
	case "rnv_search":
		result.Result = te.rnvSearch(args)
	case "rnv_list_clients":
		result.Result = te.rnvListClients(args)
	case "rnv_get_client":
		result.Result = te.rnvGetClient(args)
	case "rnv_create_client":
		result.Result = te.rnvCreateClient(args)
	case "rnv_update_client":
		result.Result = te.rnvUpdateClient(args)
	case "rnv_list_vps":
		result.Result = te.rnvListVPS(args)
	case "rnv_get_vps":
		result.Result = te.rnvGetVPS(args)
	case "rnv_list_services":
		result.Result = te.rnvListServices(args)
	case "rnv_get_service":
		result.Result = te.rnvGetService(args)
	case "rnv_assign_service":
		result.Result = te.rnvAssignService(args)
	case "rnv_dashboard_stats":
		result.Result = te.rnvDashboardStats()
	case "rnv_billing_summary":
		result.Result = te.rnvBillingSummary()
	case "rnv_list_payments":
		result.Result = te.rnvListPayments(args)
	case "rnv_create_payment":
		result.Result = te.rnvCreatePayment(args)
	case "rnv_overdue_clients":
		result.Result = te.rnvOverdueClients()
	case "rnv_service_control":
		result.Result = te.rnvServiceControl(args)
	case "rnv_record_payment":
		result.Result = te.rnvRecordPayment(args)
	case "rnv_update_payment":
		result.Result = te.rnvUpdatePayment(args)
	case "rnv_delete_payment":
		result.Result = te.rnvDeletePayment(args)
	case "rnv_schedule_task":
		result.Result = te.rnvScheduleTask(args)
	case "rnv_list_calendar":
		result.Result = te.rnvListCalendar(args)
	case "rnv_list_scheduled_tasks":
		result.Result = te.rnvListScheduledTasks(args)
	case "rnv_workflow":
		result.Result = te.rnvWorkflow(args)
	case "rnv_complete_task":
		result.Result = te.rnvCompleteTask(args)
	case "rnv_probe_url":
		result.Result = te.rnvProbeURL(args)
	case "rnv_create_service":
		result.Result = te.rnvCreateService(args)
	case "rnv_update_service":
		result.Result = te.rnvUpdateService(args)
	case "rnv_scan_services":
		result.Result = te.rnvScanServices(args)
	case "rnv_dns_lookup":
		result.Result = te.rnvDNSLookup(args)
	case "rnv_send_email":
		result.Result = te.pedirEmail(args)
	case "rnv_send_whatsapp":
		result.Result = te.pedirWhatsApp(args)
	case "rnv_create_affiliate_invite":
		result.Result = te.rnvCreateAffiliateInvite(args)
	case "rnv_whatsapp_report":
		result.Result = te.rnvWhatsAppReport(args)
	case "rnv_billing_remind":
		result.Result = te.pedirRecordatorio(args)
	case "rnv_service_health":
		result.Result = te.rnvServiceHealth(args)
	case "rnv_list_offline_services":
		result.Result = te.rnvListOfflineServices(args)
	case "odoo_todos_salud":
		result.Result = te.fleet("salud", args)
	case "odoo_errores":
		result.Result = te.fleet("registro", args)
	case "odoo_ventas":
		result.Result = te.fleet("ventas", args)
	case "rnv_topology":
		result.Result = te.rnvTopology(args)
	case "rnv_list_collaborators":
		result.Result = te.rnvListCollaborators(args)
	case "rnv_list_partidas":
		result.Result = te.rnvListPartidas(args)
	case "rnv_open_app":
		result.Result = te.rnvOpenApp(args)
	case "rnv_assign_collaborator":
		result.Result = te.rnvAssignCollaborator(args)
	case "rnv_search_whatsapp_contacts":
		result.Result = te.rnvSearchWhatsAppContacts(args)
	case "rnv_link_whatsapp_contact":
		result.Result = te.rnvLinkWhatsAppContact(args)
	default:
		result.Result = map[string]interface{}{"success": false, "error": "función desconocida: " + name}
	}
	return result
}

// ── Odoo tools ──────────────────────────────────────────────────────────────

func (te *toolExecutor) odooTest() map[string]interface{} {
	if !te.odooOK {
		oc := serviceslayer.ResolveOdooConfig(te.db, te.cfg)
		return map[string]interface{}{
			"success": false,
			"error":   "Odoo no configurado. Ve a Ajustes y configura odoo_url, odoo_db, odoo_user, odoo_key.",
			"config": map[string]interface{}{
				"hasUrl": oc.URL != "", "hasDB": oc.DB != "",
				"hasUser": oc.Username != "", "hasKey": oc.APIKey != "",
			},
		}
	}
	info, err := te.odoo.TestConnection()
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "data": info}
}

func (te *toolExecutor) odooSearchProducts(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	query := strArg(args, "query")
	limit := intArg(args, "limit", 20)
	products, err := te.odoo.SearchProducts(query, limit)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "count": len(products), "products": simplifyProducts(products)}
}

func (te *toolExecutor) odooGetProduct(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	id := intArg(args, "id", 0)
	if id <= 0 {
		return map[string]interface{}{"success": false, "error": "id requerido"}
	}
	product, err := te.odoo.GetProduct(id)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "product": simplifyProduct(product)}
}

func (te *toolExecutor) odooCreateProduct(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	name := strArg(args, "name")
	if name == "" {
		return map[string]interface{}{"success": false, "error": "name requerido"}
	}
	values := map[string]interface{}{"name": name}
	if v, ok := args["list_price"]; ok {
		values["list_price"] = toFloat(v)
	}
	if v := strArg(args, "default_code"); v != "" {
		values["default_code"] = v
	}
	if v := strArg(args, "description_sale"); v != "" {
		values["description_sale"] = v
	}
	if v, ok := args["standard_price"]; ok {
		values["standard_price"] = toFloat(v)
	}

	id, err := te.odoo.CreateProduct(values)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	product, _ := te.odoo.GetProduct(id)
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Producto creado con ID %d", id),
		"id":      id,
		"product": simplifyProduct(product),
	}
}

func (te *toolExecutor) odooUpdateProduct(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	id := intArg(args, "id", 0)
	if id <= 0 {
		return map[string]interface{}{"success": false, "error": "id requerido"}
	}

	values := map[string]interface{}{}
	for _, field := range []string{"name", "default_code", "description_sale"} {
		if v := strArg(args, field); v != "" {
			values[field] = v
		}
	}
	for _, field := range []string{"list_price", "standard_price"} {
		if v, ok := args[field]; ok {
			values[field] = toFloat(v)
		}
	}
	if v, ok := args["active"]; ok {
		values["active"] = v
	}

	if len(values) == 0 {
		return map[string]interface{}{"success": false, "error": "ningún campo para actualizar"}
	}

	ok, err := te.odoo.UpdateProduct(id, values)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	product, _ := te.odoo.GetProduct(id)
	return map[string]interface{}{
		"success": ok,
		"message": fmt.Sprintf("Producto %d actualizado", id),
		"updated": values,
		"product": simplifyProduct(product),
	}
}

func (te *toolExecutor) odooSearchPartners(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	query := strArg(args, "query")
	limit := intArg(args, "limit", 20)
	partners, err := te.odoo.SearchPartners(query, limit)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "count": len(partners), "partners": partners}
}

func (te *toolExecutor) odooListCategories(args map[string]interface{}) map[string]interface{} {
	if !te.odooOK {
		return map[string]interface{}{"success": false, "error": "Odoo no configurado"}
	}
	limit := intArg(args, "limit", 30)
	cats, err := te.odoo.ListProductCategories(limit)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "count": len(cats), "categories": cats}
}

// ── RNV tools ───────────────────────────────────────────────────────────────

func (te *toolExecutor) rnvSearch(args map[string]interface{}) map[string]interface{} {
	q := strings.TrimSpace(strArg(args, "query"))
	if q == "" {
		return map[string]interface{}{"success": false, "error": "query requerido"}
	}
	limit := intArg(args, "limit", 10)
	like := "%" + q + "%"

	var clients []models.Client
	te.db.Where("name ILIKE ? OR email ILIKE ? OR company_name ILIKE ?", like, like, like).
		Limit(limit).Find(&clients)

	var vpsList []models.VPS
	te.db.Where("name ILIKE ? OR ip_address ILIKE ?", like, like).Limit(limit).Find(&vpsList)

	var services []models.Service
	te.db.Where("name ILIKE ? OR type ILIKE ? OR url ILIKE ?", like, like, like).Limit(limit).Find(&services)

	return map[string]interface{}{
		"success":  true,
		"query":    q,
		"clients":  simplifyClients(clients),
		"vps":      simplifyVPSList(vpsList),
		"services": simplifyServices(services),
	}
}

func (te *toolExecutor) rnvListClients(args map[string]interface{}) map[string]interface{} {
	limit := intArg(args, "limit", 20)
	q := te.db.Model(&models.Client{}).Order("name asc")

	active := true
	if v, ok := args["active"]; ok {
		if b, ok := v.(bool); ok {
			active = b
		}
	}
	q = q.Where("is_active = ?", active)

	if query := strArg(args, "query"); query != "" {
		like := "%" + query + "%"
		q = q.Where("name ILIKE ? OR email ILIKE ?", like, like)
	}

	var clients []models.Client
	q.Limit(limit).Find(&clients)
	return map[string]interface{}{"success": true, "count": len(clients), "clients": simplifyClients(clients)}
}

func (te *toolExecutor) rnvGetClient(args map[string]interface{}) map[string]interface{} {
	var client models.Client
	id := strArg(args, "id")
	name := strArg(args, "name")

	if id != "" {
		if err := te.db.Preload("VPSList").Preload("Services").
			Preload("Payments", func(db *gorm.DB) *gorm.DB {
				return db.Order("date desc").Limit(5)
			}).First(&client, "id = ?", id).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "cliente no encontrado"}
		}
	} else if name != "" {
		if err := te.db.Preload("VPSList").Preload("Services").
			Preload("Payments", func(db *gorm.DB) *gorm.DB {
				return db.Order("date desc").Limit(5)
			}).Where("name ILIKE ?", "%"+name+"%").First(&client).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "cliente no encontrado: " + name}
		}
	} else {
		return map[string]interface{}{"success": false, "error": "id o name requerido"}
	}

	return map[string]interface{}{
		"success": true,
		"client": map[string]interface{}{
			"id": client.ID, "name": client.Name, "email": client.Email,
			"phone": client.Phone, "companyName": client.CompanyName,
			"monthlyFee": client.MonthlyFee, "annualFee": client.AnnualFee,
			"totalMonthlyCost": client.TotalMonthlyCost,
			"billingCycle":     client.BillingCycle, "paymentDay": client.PaymentDay,
			"paymentMonth": client.PaymentMonth, "isActive": client.IsActive,
			"currency": client.Currency, "notes": client.Notes,
			"vps":      simplifyVPSList(client.VPSList),
			"services": simplifyServices(client.Services),
			"payments": simplifyPayments(client.Payments),
		},
	}
}

func (te *toolExecutor) rnvCreateClient(args map[string]interface{}) map[string]interface{} {
	name := strArg(args, "name")
	if name == "" {
		return map[string]interface{}{"success": false, "error": "name requerido"}
	}
	client := models.Client{
		Name:         name,
		IsActive:     true,
		Currency:     normalizeCurrency(strArg(args, "currency")),
		PaymentDay:   intArg(args, "paymentDay", 1),
		BillingCycle: serviceslayer.BillingCycleMonthly,
	}
	if cycle := strArg(args, "billingCycle"); cycle == "annual" {
		client.BillingCycle = serviceslayer.BillingCycleAnnual
	}
	if _, ok := args["paymentMonth"]; ok {
		client.PaymentMonth = intArg(args, "paymentMonth", 1)
	}
	if v := strArg(args, "email"); v != "" {
		client.Email = &v
	}
	phone := strArg(args, "phone")
	if phone == "" && !boolArg(args, "sinBuscar", false) {
		// Buscar automáticamente en WhatsApp si existe el contacto
		if contacts, err := serviceslayer.FetchWhatsAppContacts(te.db, te.cfg, name, 3); err == nil && len(contacts) > 0 {
			phone = contacts[0].Number
		}
	}
	if phone != "" {
		client.Phone = &phone
	}
	if v := strArg(args, "companyName"); v != "" {
		client.CompanyName = &v
	}
	if v := strArg(args, "notes"); v != "" {
		client.Notes = &v
	}
	if v, ok := args["monthlyFee"]; ok {
		client.MonthlyFee = toFloat(v)
	}
	if v, ok := args["annualFee"]; ok {
		client.AnnualFee = toFloat(v)
	}
	if v := strArg(args, "stage"); v != "" {
		client.Stage = v
	}
	if v := strArg(args, "assessmentNotes"); v != "" {
		client.AssessmentNotes = &v
	}
	if v, ok := args["implementationFee"]; ok {
		client.ImplementationFee = toFloat(v)
	}
	if v, ok := args["implementationFeeCollaborator"]; ok {
		client.ImplementationFeeCollaborator = toFloat(v)
	}
	if v, ok := args["implementationFeeCompany"]; ok {
		client.ImplementationFeeCompany = toFloat(v)
	}
	if v, ok := args["monthlyFeeCollaborator"]; ok {
		client.MonthlyFeeCollaborator = toFloat(v)
	}
	if v, ok := args["monthlyFeeCompany"]; ok {
		client.MonthlyFeeCompany = toFloat(v)
	}
	if aff := strArg(args, "affiliateId"); aff != "" {
		var user models.User
		if te.db.Where("id = ? OR name ILIKE ?", aff, "%"+aff+"%").First(&user).Error == nil {
			client.AffiliateID = &user.ID
		}
	}

	if err := te.db.Create(&client).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}

	createdServiceMsg := ""
	serviceName := strArg(args, "serviceName")
	if serviceName == "" {
		serviceName = strArg(args, "service")
	}
	if serviceName != "" {
		var vps models.VPS
		te.db.Order("created_at asc").First(&vps)
		svc := models.Service{
			Name:        serviceName,
			Type:        strArg(args, "serviceType"),
			Status:      "running",
			ClientID:    &client.ID,
			MonthlyCost: client.MonthlyFee,
		}
		if svc.Type == "" {
			svc.Type = "web"
		}
		if vps.ID != "" {
			svc.VpsID = &vps.ID
		}
		if err := te.db.Create(&svc).Error; err == nil {
			createdServiceMsg = fmt.Sprintf(" con servicio **%s**", svc.Name)
		}
	}

	msg := fmt.Sprintf("Cliente **%s** creado%s.", client.Name, createdServiceMsg)
	if client.Phone != nil && *client.Phone != "" {
		msg += fmt.Sprintf(" Teléfono WhatsApp vinculado: **%s**.", *client.Phone)
	}

	return map[string]interface{}{
		"success": true,
		"message": msg,
		"client":  simplifyClient(client),
	}
}

func (te *toolExecutor) rnvUpdateClient(args map[string]interface{}) map[string]interface{} {
	id := strArg(args, "id")
	name := strArg(args, "clientName")
	if name == "" {
		name = strArg(args, "name")
	}

	var client models.Client
	var err error
	if id != "" {
		err = te.db.First(&client, "id = ?", id).Error
	} else if name != "" {
		err = te.db.Where("name ILIKE ?", "%"+name+"%").First(&client).Error
	} else {
		return map[string]interface{}{"success": false, "error": "id o nombre de cliente requerido"}
	}
	if err != nil {
		return map[string]interface{}{"success": false, "error": "cliente no encontrado"}
	}

	updates := map[string]interface{}{}
	if v := strArg(args, "name"); v != "" {
		updates["name"] = v
	}
	if v := strArg(args, "email"); v != "" {
		updates["email"] = v
	}
	if v := strArg(args, "phone"); v != "" {
		updates["phone"] = v
	}
	if v := strArg(args, "companyName"); v != "" {
		updates["company_name"] = v
	}
	if v := strArg(args, "notes"); v != "" {
		updates["notes"] = v
	}
	if _, ok := args["monthlyFee"]; ok {
		updates["monthly_fee"] = toFloat(args["monthlyFee"])
	}
	if _, ok := args["paymentDay"]; ok {
		updates["payment_day"] = intArg(args, "paymentDay", client.PaymentDay)
	}
	if _, ok := args["paymentMonth"]; ok {
		updates["payment_month"] = intArg(args, "paymentMonth", client.PaymentMonth)
	}
	if v := strArg(args, "billingCycle"); v != "" {
		updates["billing_cycle"] = v
	}
	if _, ok := args["annualFee"]; ok {
		updates["annual_fee"] = toFloat(args["annualFee"])
	}
	if v, ok := args["isActive"]; ok {
		updates["is_active"] = v
	}
	if v := strArg(args, "affiliateId"); v != "" {
		var user models.User
		if te.db.Where("id = ? OR name ILIKE ?", v, "%"+v+"%").First(&user).Error == nil {
			updates["affiliate_id"] = user.ID
		} else {
			updates["affiliate_id"] = v
		}
	}
	if v := strArg(args, "stage"); v != "" {
		updates["stage"] = v
	}
	if v := strArg(args, "assessmentNotes"); v != "" {
		updates["assessment_notes"] = v
	}
	if _, ok := args["implementationFee"]; ok {
		updates["implementation_fee"] = toFloat(args["implementationFee"])
	}
	if _, ok := args["implementationFeeCollaborator"]; ok {
		updates["implementation_fee_collaborator"] = toFloat(args["implementationFeeCollaborator"])
	}
	if _, ok := args["implementationFeeCompany"]; ok {
		updates["implementation_fee_company"] = toFloat(args["implementationFeeCompany"])
	}
	if _, ok := args["monthlyFeeCollaborator"]; ok {
		updates["monthly_fee_collaborator"] = toFloat(args["monthlyFeeCollaborator"])
	}
	if _, ok := args["monthlyFeeCompany"]; ok {
		updates["monthly_fee_company"] = toFloat(args["monthlyFeeCompany"])
	}

	if len(updates) == 0 {
		return map[string]interface{}{"success": false, "error": "ningún campo para actualizar"}
	}
	if err := te.db.Model(&client).Updates(updates).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	serviceslayer.RecalculateClientCost(te.db, client.ID)
	te.db.First(&client, "id = ?", client.ID)
	return map[string]interface{}{
		"success": true,
		"message": "Cliente actualizado: " + client.Name,
		"client":  simplifyClient(client),
	}
}

func (te *toolExecutor) rnvAssignCollaborator(args map[string]interface{}) map[string]interface{} {
	clientQuery := strArg(args, "client")
	if clientQuery == "" {
		clientQuery = strArg(args, "clientName")
	}
	if clientQuery == "" {
		clientQuery = strArg(args, "clientId")
	}

	collabQuery := strArg(args, "collaborator")
	if collabQuery == "" {
		collabQuery = strArg(args, "collaboratorName")
	}
	if collabQuery == "" {
		collabQuery = strArg(args, "collaboratorId")
	}

	if clientQuery == "" || collabQuery == "" {
		return map[string]interface{}{"success": false, "error": "Debes indicar el cliente y el colaborador"}
	}

	var client models.Client
	if err := te.db.Where("id = ? OR name ILIKE ?", clientQuery, "%"+clientQuery+"%").First(&client).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Cliente no encontrado: " + clientQuery}
	}

	var collab models.User
	if err := te.db.Where("(id = ? OR name ILIKE ? OR email ILIKE ?) AND role IN ('affiliate', 'collaborator', 'admin')", collabQuery, "%"+collabQuery+"%", "%"+collabQuery+"%").First(&collab).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Colaborador no encontrado: " + collabQuery}
	}

	if err := te.db.Model(&client).Update("affiliate_id", collab.ID).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Error al asignar colaborador: " + err.Error()}
	}

	return map[string]interface{}{
		"success":          true,
		"message":          fmt.Sprintf("Cliente **%s** asignado con éxito a **%s**.", client.Name, collab.Name),
		"clientId":         client.ID,
		"clientName":       client.Name,
		"collaboratorId":   collab.ID,
		"collaboratorName": collab.Name,
	}
}

func (te *toolExecutor) rnvSearchWhatsAppContacts(args map[string]interface{}) map[string]interface{} {
	query := strArg(args, "query")
	limit := intArg(args, "limit", 15)
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	contacts, err := serviceslayer.FetchWhatsAppContacts(te.db, te.cfg, query, limit)
	if err != nil {
		return map[string]interface{}{
			"success": false,
			"error":   "Error al consultar contactos de WhatsApp: " + err.Error(),
		}
	}
	return map[string]interface{}{
		"success":  true,
		"count":    len(contacts),
		"contacts": contacts,
	}
}

func (te *toolExecutor) rnvLinkWhatsAppContact(args map[string]interface{}) map[string]interface{} {
	clientQuery := strArg(args, "client")
	if clientQuery == "" {
		clientQuery = strArg(args, "clientName")
	}
	if clientQuery == "" {
		clientQuery = strArg(args, "clientId")
	}
	phone := strArg(args, "phone")

	if clientQuery == "" {
		return map[string]interface{}{"success": false, "error": "Debes especificar el cliente (nombre o ID)"}
	}

	var client models.Client
	if err := te.db.Where("id = ? OR name ILIKE ?", clientQuery, "%"+clientQuery+"%").First(&client).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Cliente no encontrado: " + clientQuery}
	}

	if phone == "" {
		contacts, err := serviceslayer.FetchWhatsAppContacts(te.db, te.cfg, client.Name, 5)
		if err != nil || len(contacts) == 0 {
			return map[string]interface{}{
				"success": false,
				"error":   fmt.Sprintf("No se encontró ningún contacto en WhatsApp con el nombre '%s'. Proporciona el número manualmente.", client.Name),
			}
		}
		phone = contacts[0].Number
	}

	phone = serviceslayer.FormatWhatsAppRecipient(phone)
	if phone == "" {
		return map[string]interface{}{"success": false, "error": "Número de teléfono inválido"}
	}

	formatted := "+" + phone
	if err := te.db.Model(&client).Update("phone", formatted).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Error al actualizar teléfono: " + err.Error()}
	}

	return map[string]interface{}{
		"success":    true,
		"message":    fmt.Sprintf("Número de WhatsApp **%s** vinculado exitosamente al cliente **%s**.", formatted, client.Name),
		"clientId":   client.ID,
		"clientName": client.Name,
		"phone":      formatted,
	}
}

func (te *toolExecutor) rnvListVPS(args map[string]interface{}) map[string]interface{} {
	q := te.db.Model(&models.VPS{}).Order("name asc")
	if status := strArg(args, "status"); status != "" {
		q = q.Where("status = ?", status)
	}
	if clientID := strArg(args, "clientId"); clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	if query := strArg(args, "query"); query != "" {
		like := "%" + query + "%"
		q = q.Where("name ILIKE ? OR ip_address ILIKE ?", like, like)
	}
	var vpsList []models.VPS
	q.Find(&vpsList)
	return map[string]interface{}{"success": true, "count": len(vpsList), "vps": simplifyVPSList(vpsList)}
}

func (te *toolExecutor) rnvGetVPS(args map[string]interface{}) map[string]interface{} {
	var vps models.VPS
	id := strArg(args, "id")
	name := strArg(args, "name")

	if id != "" {
		if err := te.db.Preload("Services").Preload("Client").First(&vps, "id = ?", id).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "VPS no encontrado"}
		}
	} else if name != "" {
		like := "%" + name + "%"
		if err := te.db.Preload("Services").Preload("Client").
			Where("name ILIKE ? OR ip_address ILIKE ?", like, like).First(&vps).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "VPS no encontrado: " + name}
		}
	} else {
		return map[string]interface{}{"success": false, "error": "id o name requerido"}
	}

	out := map[string]interface{}{
		"id": vps.ID, "name": vps.Name, "ipAddress": vps.IPAddress,
		"status": vps.Status, "provider": vps.Provider, "monthlyCost": vps.MonthlyCost,
		"sshUser": vps.SSHUser, "sshPort": vps.SSHPort, "clientId": vps.ClientID,
		"services": simplifyServices(vps.Services),
	}
	if vps.Client != nil {
		out["client"] = vps.Client.Name
	}
	return map[string]interface{}{"success": true, "vps": out}
}

func (te *toolExecutor) rnvListServices(args map[string]interface{}) map[string]interface{} {
	limit := intArg(args, "limit", 30)
	q := te.db.Model(&models.Service{}).Order("name asc")
	if vpsID := strArg(args, "vpsId"); vpsID != "" {
		q = q.Where("vps_id = ?", vpsID)
	}
	if clientID := strArg(args, "clientId"); clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	if query := strArg(args, "query"); query != "" {
		like := "%" + query + "%"
		q = q.Where("name ILIKE ? OR type ILIKE ?", like, like)
	}
	var services []models.Service
	q.Limit(limit).Find(&services)
	return map[string]interface{}{"success": true, "count": len(services), "services": simplifyServices(services)}
}

func (te *toolExecutor) rnvGetService(args map[string]interface{}) map[string]interface{} {
	var svc models.Service
	id := strArg(args, "id")
	name := strArg(args, "name")

	if id != "" {
		if err := te.db.Preload("VPS").Preload("Client").First(&svc, "id = ?", id).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "servicio no encontrado"}
		}
	} else if name != "" {
		if err := te.db.Preload("VPS").Preload("Client").
			Where("name ILIKE ?", "%"+name+"%").First(&svc).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "servicio no encontrado: " + name}
		}
	} else {
		return map[string]interface{}{"success": false, "error": "id o name requerido"}
	}

	out := map[string]interface{}{
		"id": svc.ID, "name": svc.Name, "type": svc.Type, "status": svc.Status,
		"port": svc.Port, "url": svc.URL, "monthlyCost": svc.MonthlyCost,
		"vpsId": svc.VpsID, "clientId": svc.ClientID,
	}
	if svc.VPS != nil {
		out["vps"] = svc.VPS.Name
	}
	if svc.Client != nil {
		out["client"] = svc.Client.Name
	}
	return map[string]interface{}{"success": true, "service": out}
}

func (te *toolExecutor) rnvAssignService(args map[string]interface{}) map[string]interface{} {
	serviceID := strArg(args, "serviceId")
	if serviceID == "" {
		return map[string]interface{}{"success": false, "error": "serviceId requerido"}
	}

	var svc models.Service
	if err := te.db.First(&svc, "id = ?", serviceID).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "servicio no encontrado"}
	}

	clientID := strArg(args, "clientId")
	if clientID == "" {
		clientName := strArg(args, "clientName")
		if clientName == "" {
			return map[string]interface{}{"success": false, "error": "clientId o clientName requerido"}
		}
		var client models.Client
		if err := te.db.Where("name ILIKE ?", "%"+clientName+"%").First(&client).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "cliente no encontrado: " + clientName}
		}
		clientID = client.ID
	}

	updates := map[string]interface{}{"client_id": clientID}
	if v, ok := args["monthlyCost"]; ok {
		updates["monthly_cost"] = toFloat(v)
	}
	if err := te.db.Model(&svc).Updates(updates).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}

	te.db.Preload("Client").First(&svc, "id = ?", serviceID)
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Servicio %s asignado", svc.Name),
		"service": map[string]interface{}{
			"id": svc.ID, "name": svc.Name, "clientId": svc.ClientID,
			"monthlyCost": svc.MonthlyCost,
			"client":      ptrStr(svc.Client),
		},
	}
}

func (te *toolExecutor) rnvDashboardStats() map[string]interface{} {
	var clientCount, vpsCount, serviceCount int64
	var totalExpenses float64

	te.db.Model(&models.Client{}).Where("is_active = true").Count(&clientCount)
	te.db.Model(&models.VPS{}).Count(&vpsCount)
	te.db.Model(&models.Service{}).Count(&serviceCount)
	te.db.Model(&models.VPS{}).Select("COALESCE(SUM(monthly_cost),0)").Scan(&totalExpenses)

	var totalRevenue float64
	var clients []models.Client
	te.db.Where("is_active = true").Find(&clients)
	for _, c := range clients {
		totalRevenue += serviceslayer.ClientChargeAmount(c)
	}

	var running, stopped int64
	te.db.Model(&models.VPS{}).Where("status = ?", "running").Count(&running)
	te.db.Model(&models.VPS{}).Where("status = ?", "stopped").Count(&stopped)

	return map[string]interface{}{
		"success": true,
		"stats": map[string]interface{}{
			"clients":        clientCount,
			"vps":            vpsCount,
			"vpsRunning":     running,
			"vpsStopped":     stopped,
			"services":       serviceCount,
			"monthlyRevenue": totalRevenue,
			"monthlyExpense": totalExpenses,
			"netProfit":      totalRevenue - totalExpenses,
		},
	}
}

func (te *toolExecutor) rnvBillingSummary() map[string]interface{} {
	var clients []models.Client
	te.db.Where("is_active = true").Find(&clients)

	var totalRevenue, totalExpenses float64
	te.db.Model(&models.VPS{}).Select("COALESCE(SUM(monthly_cost),0)").Scan(&totalExpenses)
	for _, c := range clients {
		totalRevenue += serviceslayer.ClientChargeAmount(c)
	}

	now := time.Now()
	day := now.Day()
	var upcoming []models.Client
	te.db.Where("is_active = true AND payment_day BETWEEN ? AND ?", day, day+5).
		Order("payment_day asc").Find(&upcoming)

	upcomingOut := make([]map[string]interface{}, 0, len(upcoming))
	for _, c := range clients {
		upcomingOut = append(upcomingOut, map[string]interface{}{
			"id": c.ID, "name": c.Name, "paymentDay": c.PaymentDay,
			"paymentMonth": c.PaymentMonth, "billingCycle": serviceslayer.ClientBillingCycle(c),
			"amount": serviceslayer.ClientChargeAmount(c),
		})
	}

	return map[string]interface{}{
		"success": true,
		"billing": map[string]interface{}{
			"totalRevenue":     totalRevenue,
			"totalExpenses":    totalExpenses,
			"netProfit":        totalRevenue - totalExpenses,
			"clientCount":      len(clients),
			"upcomingPayments": upcomingOut,
		},
	}
}

func (te *toolExecutor) rnvListPayments(args map[string]interface{}) map[string]interface{} {
	limit := intArg(args, "limit", 20)
	q := te.db.Model(&models.Payment{}).Order("date desc").Preload("Client")
	if clientID := strArg(args, "clientId"); clientID != "" {
		q = q.Where("client_id = ?", clientID)
	}
	var payments []models.Payment
	q.Limit(limit).Find(&payments)
	return map[string]interface{}{"success": true, "count": len(payments), "payments": simplifyPayments(payments)}
}

func normalizeCurrency(cur string) string {
	c := strings.ToUpper(strings.TrimSpace(cur))
	switch c {
	case "PESOS", "PESO", "RD", "RD$", "DOP":
		return "DOP"
	case "DOLARES", "DÓLARES", "DOLAR", "DÓLAR", "USD", "$":
		return "USD"
	}
	if c != "" {
		return c
	}
	return "USD"
}

func (te *toolExecutor) rnvCreatePayment(args map[string]interface{}) map[string]interface{} {
	amount := toFloat(args["amount"])
	if amount <= 0 {
		return map[string]interface{}{"success": false, "error": "amount debe ser mayor a 0"}
	}

	clientID := strArg(args, "clientId")
	if clientID == "" {
		clientName := strArg(args, "clientName")
		if clientName == "" {
			return map[string]interface{}{"success": false, "error": "clientId o clientName requerido"}
		}
		var client models.Client
		if err := te.db.Where("name ILIKE ?", "%"+clientName+"%").First(&client).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "cliente no encontrado: " + clientName}
		}
		clientID = client.ID
	}

	currency := normalizeCurrency(strArg(args, "currency"))
	status := strArg(args, "status")
	if status == "" {
		status = "completed"
	}

	payment := models.Payment{
		Amount:   amount,
		Currency: currency,
		Date:     time.Now(),
		Status:   status,
		ClientID: clientID,
	}
	if notes := strArg(args, "notes"); notes != "" {
		payment.Notes = &notes
	}

	if err := te.db.Create(&payment).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}

	var client models.Client
	te.db.First(&client, "id = ?", clientID)

	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Pago de %.2f %s registrado para %s", amount, currency, client.Name),
		"payment": map[string]interface{}{
			"id": payment.ID, "amount": payment.Amount, "currency": payment.Currency,
			"status": payment.Status, "clientId": payment.ClientID, "client": client.Name,
			"date": payment.Date.Format("2006-01-02"),
		},
	}
}

func (te *toolExecutor) rnvOverdueClients() map[string]interface{} {
	now := time.Now()
	var clients []models.Client
	te.db.Where("is_active = true").Find(&clients)
	overdue := make([]map[string]interface{}, 0)

	for _, c := range clients {
		isOverdue, daysLate, amount := serviceslayer.ClientOverdueInfo(te.db, c, now)
		if !isOverdue {
			continue
		}
		overdue = append(overdue, map[string]interface{}{
			"id": c.ID, "name": c.Name, "paymentDay": c.PaymentDay,
			"paymentMonth": c.PaymentMonth, "billingCycle": serviceslayer.ClientBillingCycle(c),
			"amount": amount, "daysOverdue": daysLate,
		})
	}

	return map[string]interface{}{"success": true, "count": len(overdue), "clients": overdue}
}

func (te *toolExecutor) rnvServiceControl(args map[string]interface{}) map[string]interface{} {
	if te.cfg.MasterPassword == "" {
		return map[string]interface{}{"success": false, "error": "MASTER_PASSWORD no configurado para SSH"}
	}
	serviceID := strArg(args, "serviceId")
	serviceName := strArg(args, "serviceName")
	action := strArg(args, "action")
	if action == "" {
		action = "restart"
	}

	var svc models.Service
	q := te.db.Preload("VPS")
	if serviceID != "" {
		q = q.Where("id = ?", serviceID)
	} else if serviceName != "" {
		q = q.Where("name ILIKE ?", "%"+serviceName+"%")
	} else {
		return map[string]interface{}{"success": false, "error": "serviceId o serviceName requerido"}
	}
	if err := q.First(&svc).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "servicio no encontrado"}
	}
	if svc.VPS == nil && svc.VpsID != nil {
		var vps models.VPS
		if te.db.First(&vps, "id = ?", *svc.VpsID).Error == nil {
			svc.VPS = &vps
		}
	}
	if svc.VPS == nil {
		return map[string]interface{}{"success": false, "error": "servicio sin VPS"}
	}

	cmd, err := serviceslayer.ServiceControlCommand(svc, action)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	sshCfg := serviceslayer.VPSSSHConfig(*svc.VPS, te.cfg)
	result := serviceslayer.SSHExec(sshCfg, cmd, 60)

	return map[string]interface{}{
		"success": result.Success,
		"service": svc.Name,
		"action":  action,
		"host":    svc.VPS.IPAddress,
		"command": cmd,
		"output":  result.Output,
		"error":   result.Error,
	}
}

func (te *toolExecutor) rnvRecordPayment(args map[string]interface{}) map[string]interface{} {
	clientName := strArg(args, "clientName")
	clientID := strArg(args, "clientId")
	if clientID == "" && clientName != "" {
		var cl models.Client
		if te.db.Where("name ILIKE ?", "%"+clientName+"%").First(&cl).Error == nil {
			clientID = cl.ID
		}
	}
	if clientID == "" {
		return map[string]interface{}{"success": false, "error": "clientId o clientName requerido"}
	}
	var cl models.Client
	if err := te.db.First(&cl, "id = ?", clientID).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "cliente no encontrado"}
	}
	amount := toFloat(args["amount"])
	if amount <= 0 {
		amount = serviceslayer.ClientChargeAmount(cl)
	}

	curArg := strArg(args, "currency")
	var currency string
	if curArg != "" {
		currency = normalizeCurrency(curArg)
	} else if cl.Currency != "" {
		currency = normalizeCurrency(cl.Currency)
	} else {
		currency = "USD"
	}

	return te.rnvCreatePayment(map[string]interface{}{
		"clientId": clientID,
		"amount":   amount,
		"currency": currency,
		"notes":    strArg(args, "notes"),
		"status":   strArg(args, "status"),
	})
}

func (te *toolExecutor) rnvUpdatePayment(args map[string]interface{}) map[string]interface{} {
	paymentID := strArg(args, "paymentId")
	if paymentID == "" {
		paymentID = strArg(args, "id")
	}

	var payment models.Payment
	if paymentID != "" {
		if err := te.db.Preload("Client").First(&payment, "id = ?", paymentID).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "Pago no encontrado con ID " + paymentID}
		}
	} else {
		clientName := strArg(args, "clientName")
		if clientName == "" {
			clientName = strArg(args, "client")
		}
		if clientName == "" {
			return map[string]interface{}{"success": false, "error": "Indica paymentId o el nombre del cliente"}
		}
		var client models.Client
		if err := te.db.Where("id = ? OR name ILIKE ?", clientName, "%"+clientName+"%").First(&client).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "Cliente no encontrado: " + clientName}
		}
		if err := te.db.Where("client_id = ?", client.ID).Order("date desc, created_at desc").First(&payment).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "No se encontraron pagos previos para " + client.Name}
		}
		payment.Client = &client
	}

	updates := map[string]interface{}{}
	if amt, ok := args["amount"]; ok {
		updates["amount"] = toFloat(amt)
	}
	if cur := strArg(args, "currency"); cur != "" {
		updates["currency"] = normalizeCurrency(cur)
	}
	if status := strArg(args, "status"); status != "" {
		updates["status"] = status
	}
	if notes := strArg(args, "notes"); notes != "" {
		updates["notes"] = notes
	}

	if len(updates) == 0 {
		return map[string]interface{}{"success": false, "error": "Ningún cambio especificado para el pago"}
	}

	if err := te.db.Model(&payment).Updates(updates).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Error al actualizar pago: " + err.Error()}
	}

	te.db.Preload("Client").First(&payment, "id = ?", payment.ID)
	clientNameStr := ""
	if payment.Client != nil {
		clientNameStr = payment.Client.Name
	}

	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Pago actualizado con éxito: %.2f %s (%s) para **%s**", payment.Amount, payment.Currency, payment.Status, clientNameStr),
		"payment": map[string]interface{}{
			"id": payment.ID, "amount": payment.Amount, "currency": payment.Currency,
			"status": payment.Status, "clientId": payment.ClientID, "client": clientNameStr,
			"date": payment.Date.Format("2006-01-02"),
		},
	}
}

func (te *toolExecutor) rnvDeletePayment(args map[string]interface{}) map[string]interface{} {
	paymentID := strArg(args, "paymentId")
	if paymentID == "" {
		paymentID = strArg(args, "id")
	}

	var payment models.Payment
	if paymentID != "" {
		if err := te.db.Preload("Client").First(&payment, "id = ?", paymentID).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "Pago no encontrado con ID " + paymentID}
		}
	} else {
		clientName := strArg(args, "clientName")
		if clientName == "" {
			clientName = strArg(args, "client")
		}
		if clientName == "" {
			return map[string]interface{}{"success": false, "error": "Indica paymentId o el nombre del cliente"}
		}
		var client models.Client
		if err := te.db.Where("id = ? OR name ILIKE ?", clientName, "%"+clientName+"%").First(&client).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "Cliente no encontrado: " + clientName}
		}
		if err := te.db.Where("client_id = ?", client.ID).Order("date desc, created_at desc").First(&payment).Error; err != nil {
			return map[string]interface{}{"success": false, "error": "No hay pagos registrados para " + client.Name}
		}
		payment.Client = &client
	}

	clientNameStr := ""
	if payment.Client != nil {
		clientNameStr = payment.Client.Name
	}
	oldAmount := payment.Amount
	oldCur := payment.Currency

	if err := te.db.Delete(&payment).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Error al eliminar pago: " + err.Error()}
	}

	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Pago de %.2f %s para **%s** anulado y eliminado del sistema.", oldAmount, oldCur, clientNameStr),
	}
}

func (te *toolExecutor) rnvScheduleTask(args map[string]interface{}) map[string]interface{} {
	title := strArg(args, "title")
	if title == "" {
		return map[string]interface{}{"success": false, "error": "title requerido"}
	}
	dateStr := strArg(args, "date")
	if dateStr == "" {
		return map[string]interface{}{"success": false, "error": "date requerido (YYYY-MM-DD o YYYY-MM-DDTHH:MM)"}
	}
	scheduledAt, err := time.ParseInLocation("2006-01-02T15:04", dateStr, zonaRD)
	if err != nil {
		scheduledAt, err = time.Parse("2006-01-02", dateStr)
		if err != nil {
			return map[string]interface{}{"success": false, "error": "fecha inválida: use YYYY-MM-DD"}
		}
		scheduledAt = time.Date(scheduledAt.Year(), scheduledAt.Month(), scheduledAt.Day(), 9, 0, 0, 0, zonaRD)
	}

	taskType := strArg(args, "type")
	if taskType == "" {
		taskType = "reminder"
	}
	task := models.ScheduledTask{
		Title: title, Type: taskType, ScheduledAt: scheduledAt, Status: "pending",
		NotifyEmail: boolArg(args, "notifyEmail", true),
	}
	if desc := strArg(args, "description"); desc != "" {
		task.Description = &desc
	}
	clientID := strArg(args, "clientId")
	if clientID == "" && strArg(args, "clientName") != "" {
		var cl models.Client
		if te.db.Where("name ILIKE ?", "%"+strArg(args, "clientName")+"%").First(&cl).Error == nil {
			clientID = cl.ID
		}
	}
	if clientID != "" {
		task.ClientID = &clientID
	}
	serviceID := strArg(args, "serviceId")
	if serviceID == "" && strArg(args, "serviceName") != "" {
		var svc models.Service
		if te.db.Where("name ILIKE ?", "%"+strArg(args, "serviceName")+"%").First(&svc).Error == nil {
			serviceID = svc.ID
		}
	}
	if serviceID != "" {
		task.ServiceID = &serviceID
		if task.ClientID == nil {
			var svc models.Service
			if te.db.First(&svc, "id = ?", serviceID).Error == nil && svc.ClientID != nil {
				task.ClientID = svc.ClientID
			}
		}
	}

	if err := te.db.Create(&task).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Tarea anotada para el %s", scheduledAt.In(zonaRD).Format("02/01/2006 a las 3:04 PM")),
		"task": map[string]interface{}{
			"id": task.ID, "title": task.Title, "type": task.Type,
			"scheduledAt": task.ScheduledAt.Format(time.RFC3339), "status": task.Status,
		},
	}
}

func (te *toolExecutor) rnvListCalendar(args map[string]interface{}) map[string]interface{} {
	from := strArg(args, "from")
	to := strArg(args, "to")
	now := time.Now()
	if from == "" {
		from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}
	if to == "" {
		to = time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
	}

	var clients []models.Client
	te.db.Where("is_active = true").Find(&clients)
	events := []map[string]interface{}{}

	fromT, _ := time.Parse("2006-01-02", from)
	toT, _ := time.Parse("2006-01-02", to)

	for _, cl := range clients {
		for d := fromT; !d.After(toT); d = d.AddDate(0, 0, 1) {
			due := serviceslayer.ClientDueDate(cl, d)
			if due.Format("2006-01-02") == d.Format("2006-01-02") {
				evType := "due"
				if serviceslayer.ClientPaidForPeriod(te.db, cl, due) {
					evType = "paid"
				} else if time.Now().After(due) {
					if o, _, _ := serviceslayer.ClientOverdueInfo(te.db, cl, time.Now()); o {
						evType = "overdue"
					}
				}
				events = append(events, map[string]interface{}{
					"type": evType, "date": due.Format("2006-01-02"),
					"title":    "Cobro " + serviceslayer.BillingCycleLabel(cl) + ": " + cl.Name,
					"clientId": cl.ID, "amount": serviceslayer.ClientChargeAmount(cl),
					"billingCycle": serviceslayer.ClientBillingCycle(cl),
				})
			}
		}
	}

	var tasks []models.ScheduledTask
	te.db.Where("scheduled_at >= ? AND scheduled_at <= ?", fromT, toT.Add(24*time.Hour)).
		Order("scheduled_at asc").Find(&tasks)
	for _, t := range tasks {
		events = append(events, map[string]interface{}{
			"type": "task", "date": t.ScheduledAt.Format("2006-01-02"),
			"title": t.Title, "taskType": t.Type, "status": t.Status, "id": t.ID,
		})
	}

	return map[string]interface{}{"success": true, "count": len(events), "events": events, "from": from, "to": to}
}

func (te *toolExecutor) rnvListScheduledTasks(args map[string]interface{}) map[string]interface{} {
	q := te.db.Preload("Client").Preload("Service").Order("scheduled_at asc")
	status := strArg(args, "status")
	if status == "" {
		status = "pending"
	}
	q = q.Where("status = ?", status)
	if taskType := strArg(args, "type"); taskType != "" {
		q = q.Where("type = ?", taskType)
	}
	if serviceID := strArg(args, "serviceId"); serviceID != "" {
		q = q.Where("service_id = ?", serviceID)
	}
	limit := intArg(args, "limit", 30)
	var tasks []models.ScheduledTask
	q.Limit(limit).Find(&tasks)
	now := time.Now()
	out := make([]map[string]interface{}, 0, len(tasks))
	overdueCount := 0
	staleCount := 0
	for _, t := range tasks {
		daysPending := int(now.Sub(t.ScheduledAt).Hours() / 24)
		overdue := t.ScheduledAt.Before(now) && t.Status == "pending"
		stale := t.Status == "pending" && daysPending > 3
		if overdue {
			overdueCount++
		}
		if stale {
			staleCount++
		}
		item := map[string]interface{}{
			"id": t.ID, "title": t.Title, "type": t.Type, "status": t.Status,
			"scheduledAt": t.ScheduledAt.Format("2006-01-02 15:04"),
			"overdue":     overdue, "daysPending": daysPending, "stale": stale,
		}
		if t.Description != nil {
			item["description"] = *t.Description
		}
		if t.Client != nil {
			item["clientName"] = t.Client.Name
		}
		if t.Service != nil {
			item["serviceId"] = t.Service.ID
			item["serviceName"] = t.Service.Name
		}
		out = append(out, item)
	}
	return map[string]interface{}{
		"success": true, "count": len(out), "tasks": out,
		"summary": map[string]interface{}{
			"overdue": overdueCount, "stale": staleCount,
			"hint": "stale = pendiente hace más de 3 días; overdue = fecha programada ya pasó",
		},
	}
}

func (te *toolExecutor) rnvWorkflow(args map[string]interface{}) map[string]interface{} {
	q := te.db.Preload("Client").Preload("Service").
		Where("status = ? AND type = ?", "pending", "work").
		Order("scheduled_at asc")
	if serviceID := strArg(args, "serviceId"); serviceID != "" {
		q = q.Where("service_id = ?", serviceID)
	}
	limit := intArg(args, "limit", 50)
	var tasks []models.ScheduledTask
	q.Limit(limit).Find(&tasks)

	now := time.Now()
	byService := map[string]map[string]interface{}{}
	alerts := []string{}
	overdue := 0
	stale := 0

	for _, t := range tasks {
		days := int(now.Sub(t.ScheduledAt).Hours() / 24)
		isOverdue := t.ScheduledAt.Before(now)
		isStale := days > 3
		if isOverdue {
			overdue++
		}
		if isStale {
			stale++
		}
		item := map[string]interface{}{
			"id": t.ID, "title": t.Title, "scheduledAt": t.ScheduledAt.Format("2006-01-02 15:04"),
			"overdue": isOverdue, "daysPending": days, "stale": isStale,
		}
		if t.Description != nil {
			item["description"] = *t.Description
		}
		svcKey := "sin-app"
		svcName := "Sin app asignada"
		if t.Service != nil {
			svcKey = t.Service.ID
			svcName = t.Service.Name
		}
		if _, ok := byService[svcKey]; !ok {
			byService[svcKey] = map[string]interface{}{
				"serviceId": svcKey, "serviceName": svcName, "tasks": []map[string]interface{}{},
			}
		}
		taskList := byService[svcKey]["tasks"].([]map[string]interface{})
		byService[svcKey]["tasks"] = append(taskList, item)
		if isOverdue {
			alerts = append(alerts, fmt.Sprintf("⚠️ VENCIDA: \"%s\" en %s (%d días)", t.Title, svcName, days))
		} else if isStale {
			alerts = append(alerts, fmt.Sprintf("⏳ Estancada: \"%s\" en %s (%d días pendiente)", t.Title, svcName, days))
		}
	}

	groups := make([]map[string]interface{}, 0, len(byService))
	for _, g := range byService {
		tasks := g["tasks"].([]map[string]interface{})
		g["count"] = len(tasks)
		groups = append(groups, g)
	}

	msg := fmt.Sprintf("%d tareas de trabajo pendientes", len(tasks))
	if overdue > 0 {
		msg += fmt.Sprintf("; %d vencidas", overdue)
	}
	if stale > 0 {
		msg += fmt.Sprintf("; %d estancadas (+3 días)", stale)
	}

	return map[string]interface{}{
		"success": true,
		"message": msg,
		"total":   len(tasks),
		"summary": map[string]interface{}{"overdue": overdue, "stale": stale, "pending": len(tasks)},
		"alerts":  alerts,
		"groups":  groups,
	}
}

func (te *toolExecutor) rnvProbeURL(args map[string]interface{}) map[string]interface{} {
	raw := strArg(args, "url")
	if raw == "" {
		return map[string]interface{}{"success": false, "error": "url requerida"}
	}
	pr := serviceslayer.ProbeURLWithDB(te.db, raw)
	return map[string]interface{}{"success": true, "data": pr}
}

func (te *toolExecutor) rnvCreateService(args map[string]interface{}) map[string]interface{} {
	name := strArg(args, "name")
	svcType := strArg(args, "type")
	if svcType == "" {
		svcType = "web"
	}
	vpsID := strArg(args, "vpsId")
	vpsName := strArg(args, "vpsName")
	if vpsID == "" && vpsName != "" {
		var vps models.VPS
		if te.db.Where("name ILIKE ?", "%"+vpsName+"%").First(&vps).Error == nil {
			vpsID = vps.ID
		}
	}
	if vpsID == "" {
		return map[string]interface{}{"success": false, "error": "vpsId o vpsName requerido"}
	}
	rawURL := strArg(args, "url")
	if name == "" && rawURL != "" {
		pr := serviceslayer.ProbeURL(rawURL)
		name = pr.SuggestedName
		if svcType == "web" && pr.SuggestedType != "" {
			svcType = pr.SuggestedType
		}
	}
	if name == "" {
		return map[string]interface{}{"success": false, "error": "name o url requerido"}
	}
	svc := models.Service{
		Name: name, Type: svcType, Status: strArg(args, "status"),
		VpsID: &vpsID,
	}
	if svc.Status == "" {
		svc.Status = "running"
	}
	if rawURL != "" {
		norm := serviceslayer.NormalizeURL(rawURL)
		svc.URL = &norm
		pr := serviceslayer.ProbeURLWithDB(te.db, norm)
		if pr.SuggestedType != "" && svcType == "web" {
			svc.Type = pr.SuggestedType
		}
		if pr.Status != "" {
			svc.Status = pr.Status
		}
	}
	clientID := strArg(args, "clientId")
	if clientID == "" {
		clientName := strArg(args, "clientName")
		if clientName != "" {
			var cl models.Client
			if te.db.Where("name ILIKE ?", "%"+clientName+"%").First(&cl).Error == nil {
				clientID = cl.ID
			}
		}
	}
	if clientID != "" {
		svc.ClientID = &clientID
	}
	if mc := toFloat(args["monthlyCost"]); mc > 0 {
		svc.MonthlyCost = mc
	}
	serviceslayer.EnrichServiceIcon(&svc)
	if err := te.db.Create(&svc).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	if svc.ClientID != nil {
		serviceslayer.RecalculateClientCost(te.db, *svc.ClientID)
	}
	return map[string]interface{}{
		"success": true,
		"message": "Servicio creado: " + svc.Name,
		"service": map[string]interface{}{
			"id": svc.ID, "name": svc.Name, "type": svc.Type, "url": svc.URL,
			"faviconUrl": svc.FaviconURL, "vpsId": svc.VpsID, "clientId": svc.ClientID,
		},
	}
}

func (te *toolExecutor) rnvUpdateService(args map[string]interface{}) map[string]interface{} {
	id := strArg(args, "serviceId")
	if id == "" {
		id = strArg(args, "id")
	}
	name := strArg(args, "name")
	var svc models.Service
	q := te.db
	if id != "" {
		q = q.Where("id = ?", id)
	} else if name != "" {
		q = q.Where("name ILIKE ?", "%"+name+"%")
	} else {
		return map[string]interface{}{"success": false, "error": "serviceId o name requerido"}
	}
	if err := q.First(&svc).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "servicio no encontrado"}
	}
	updates := map[string]interface{}{}
	if v := strArg(args, "url"); v != "" {
		norm := serviceslayer.NormalizeURL(v)
		updates["url"] = norm
		svc.URL = &norm
	}
	if v := strArg(args, "type"); v != "" {
		updates["type"] = v
		svc.Type = v
	}
	if v := strArg(args, "status"); v != "" {
		updates["status"] = v
	}
	if v := strArg(args, "name"); v != "" && id != "" {
		updates["name"] = v
	}
	if mc := toFloat(args["monthlyCost"]); mc > 0 {
		updates["monthly_cost"] = mc
	}
	if vpsID := strArg(args, "vpsId"); vpsID != "" {
		updates["vps_id"] = vpsID
	}
	if clientID := strArg(args, "clientId"); clientID != "" {
		updates["client_id"] = clientID
	}
	if len(updates) == 0 {
		return map[string]interface{}{"success": false, "error": "sin cambios"}
	}
	if svc.URL != nil {
		serviceslayer.EnrichServiceIcon(&svc)
		if svc.FaviconURL != nil {
			updates["favicon_url"] = *svc.FaviconURL
		}
	}
	if err := te.db.Model(&svc).Updates(updates).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	te.db.First(&svc, "id = ?", svc.ID)
	return map[string]interface{}{"success": true, "message": "Servicio actualizado", "service": simplifyServiceOne(svc)}
}

func simplifyServiceOne(s models.Service) map[string]interface{} {
	return map[string]interface{}{
		"id": s.ID, "name": s.Name, "type": s.Type, "status": s.Status,
		"url": s.URL, "faviconUrl": s.FaviconURL, "vpsId": s.VpsID, "clientId": s.ClientID,
	}
}

func (te *toolExecutor) rnvScanServices(args map[string]interface{}) map[string]interface{} {
	if te.cfg.MasterPassword == "" {
		return map[string]interface{}{"success": false, "error": "MASTER_PASSWORD no configurado para escaneo SSH"}
	}
	vpsID := strArg(args, "vpsId")
	results, err := serviceslayer.ScanAllVPS(te.db, te.cfg, vpsID)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	totalFound, totalCreated, totalUpdated := 0, 0, 0
	out := make([]map[string]interface{}, 0, len(results))
	for _, r := range results {
		totalFound += len(r.Found)
		totalCreated += r.Created
		totalUpdated += r.Updated
		item := map[string]interface{}{
			"vpsId": r.VpsID, "vpsName": r.VpsName, "ip": r.IP,
			"success": r.Success, "created": r.Created, "updated": r.Updated,
			"found": len(r.Found),
		}
		if r.Error != "" {
			item["error"] = r.Error
		}
		out = append(out, item)
	}
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Escaneo: %d encontrados, %d creados, %d actualizados", totalFound, totalCreated, totalUpdated),
		"results": out,
		"totals":  map[string]interface{}{"found": totalFound, "created": totalCreated, "updated": totalUpdated},
	}
}

func (te *toolExecutor) rnvDNSLookup(args map[string]interface{}) map[string]interface{} {
	host := strArg(args, "hostname")
	if host == "" {
		host = strArg(args, "url")
	}
	if host == "" {
		return map[string]interface{}{"success": false, "error": "hostname o url requerido"}
	}
	return serviceslayer.DNSLookupWithVPS(te.db, host)
}

func (te *toolExecutor) rnvSendEmail(args map[string]interface{}) map[string]interface{} {
	to := strArg(args, "to")
	subject := strArg(args, "subject")
	body := strArg(args, "body")
	if to == "" || subject == "" || body == "" {
		return map[string]interface{}{"success": false, "error": "to, subject y body requeridos"}
	}
	htmlBody := body
	if !boolArg(args, "isHtml", false) {
		htmlBody = fmt.Sprintf("<pre>%s</pre>", body)
	}
	if err := serviceslayer.SendEmail(te.db, te.cfg, to, subject, htmlBody); err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{"success": true, "message": "Email enviado a " + to}
}

func (te *toolExecutor) rnvSendWhatsApp(args map[string]interface{}) map[string]interface{} {
	to := strArg(args, "to")
	text := strArg(args, "text")
	force := boolArg(args, "force", false)
	if text == "" {
		return map[string]interface{}{"success": false, "error": "text requerido"}
	}
	// Solo mensajes a un número concreto (cliente). Sin 'to' = admin → correo.
	if to == "" {
		if te.cfg.NotificationEmail == "" {
			return map[string]interface{}{"success": false, "error": "WhatsApp al admin desactivado. Usa email (NOTIFICATION_EMAIL) o indica 'to' = teléfono del cliente"}
		}
		html := fmt.Sprintf(`<pre style="font-family:sans-serif;white-space:pre-wrap">%s</pre>`, text)
		if err := serviceslayer.SendEmail(te.db, te.cfg, te.cfg.NotificationEmail, "RNV — mensaje", html); err != nil {
			return map[string]interface{}{"success": false, "error": err.Error()}
		}
		return map[string]interface{}{"success": true, "message": "Enviado por correo al admin (WhatsApp solo para clientes/OTP)", "channel": "email"}
	}

	cleanTo := serviceslayer.FormatWhatsAppRecipient(to)
	isKnown := serviceslayer.IsKnownWhatsAppRecipient(te.db, te.cfg, to)
	if !isKnown {
		// Verificar si es un usuario o afiliado registrado
		var user models.User
		if te.db.Where("phone = ? OR phone = ?", cleanTo, to).First(&user).Error == nil {
			isKnown = true
		}
		// O una invitación existente
		var invite models.AffiliateInvite
		if te.db.Where("phone = ? OR phone = ?", cleanTo, to).First(&invite).Error == nil {
			isKnown = true
		}
	}

	if !isKnown && !force {
		return map[string]interface{}{
			"success": false,
			"error":   fmt.Sprintf("El número %s no está guardado previamente en la libreta. Si confirmas que deseas enviarle este mensaje, indica force=true o solicita confirmación.", to),
			"needConfirm": true,
		}
	}

	sent, err := serviceslayer.SendWhatsAppTo(te.db, te.cfg, to, text)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("WhatsApp enviado a %s", strings.Join(sent, ", ")),
		"sentTo":  sent,
	}
}

func (te *toolExecutor) rnvCreateAffiliateInvite(args map[string]interface{}) map[string]interface{} {
	phone := strArg(args, "phone")
	name := strArg(args, "name")
	email := strArg(args, "email")
	note := strArg(args, "note")
	daysValid := intArg(args, "daysValid", 7)
	if daysValid <= 0 {
		daysValid = 7
	}
	sendWA := boolArg(args, "sendWhatsApp", true)

	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		return map[string]interface{}{"success": false, "error": "Error generando token: " + err.Error()}
	}
	token := hex.EncodeToString(tokenBytes)

	var ptrName, ptrEmail, ptrPhone, ptrNote *string
	if name != "" {
		ptrName = &name
	}
	if email != "" {
		ptrEmail = &email
	}
	if phone != "" {
		ptrPhone = &phone
	}
	if note != "" {
		ptrNote = &note
	}

	invite := models.AffiliateInvite{
		Token:     token,
		Name:      ptrName,
		Email:     ptrEmail,
		Phone:     ptrPhone,
		Note:      ptrNote,
		CreatedBy: "asistente-ia",
		ExpiresAt: time.Now().AddDate(0, 0, daysValid),
		Used:      false,
	}

	if err := te.db.Create(&invite).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "Error guardando invitación: " + err.Error()}
	}

	baseURL := te.cfg.AppURL
	if baseURL == "" {
		baseURL = "https://rnv.renace.tech"
	}
	baseURL = strings.TrimSuffix(baseURL, "/")
	inviteURL := fmt.Sprintf("%s/afiliados/registro?token=%s", baseURL, token)

	greeting := "¡Hola!"
	if name != "" {
		greeting = fmt.Sprintf("¡Hola %s!", name)
	}

	waMessage := fmt.Sprintf(
		"👋 *%s*\n\nTe comparto tu enlace de acceso como *Colaborador / Afiliado* en *RNV Manager (RENACE)*.\n\nCompleta tu registro aquí para acceder a tu panel:\n🔗 %s\n\n⏰ _Este enlace es de uso único y expira en %d días._",
		greeting, inviteURL, daysValid,
	)

	cleanPhone := ""
	for _, r := range phone {
		if r >= '0' && r <= '9' {
			cleanPhone += string(r)
		}
	}

	waSent := false
	var waErr string
	if sendWA && cleanPhone != "" {
		if err := serviceslayer.SendWhatsApp(te.db, te.cfg, cleanPhone, waMessage); err != nil {
			waErr = err.Error()
		} else {
			waSent = true
		}
	}

	resMsg := fmt.Sprintf("Invitación generada con éxito para %s (válida por %d días).", phone, daysValid)
	if waSent {
		resMsg += " ¡Mensaje de WhatsApp con el enlace de registro enviado satisfactoriamente!"
	} else if waErr != "" {
		resMsg += fmt.Sprintf(" (Alerta WhatsApp: %s. El enlace es: %s)", waErr, inviteURL)
	}

	return map[string]interface{}{
		"success":       true,
		"message":       resMsg,
		"token":         token,
		"inviteUrl":     inviteURL,
		"phone":         cleanPhone,
		"whatsappSent":  waSent,
		"whatsappError": waErr,
	}
}

func (te *toolExecutor) rnvWhatsAppReport(args map[string]interface{}) map[string]interface{} {
	report := strArg(args, "report")
	if report == "" {
		report = strArg(args, "type")
	}
	if report == "" {
		return map[string]interface{}{"success": false, "error": "report requerido (dashboard, billing, offline, topology, workflow, overdue, vps, client, services)"}
	}
	opts := serviceslayer.ReportOptions{
		ClientID:    strArg(args, "clientId"),
		ClientName:  strArg(args, "clientName"),
		VpsID:       strArg(args, "vpsId"),
		VpsName:     strArg(args, "vpsName"),
		ServiceID:   strArg(args, "serviceId"),
		ServiceName: strArg(args, "serviceName"),
	}
	// Reportes al admin van por correo, no WhatsApp
	text, err := serviceslayer.BuildWhatsAppReport(te.db, te.cfg, report, opts)
	if err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	if te.cfg.NotificationEmail == "" {
		return map[string]interface{}{"success": false, "error": "NOTIFICATION_EMAIL no configurado — reportes van por correo"}
	}
	html := fmt.Sprintf(`<pre style="font-family:sans-serif;white-space:pre-wrap">%s</pre>`, text)
	subj := fmt.Sprintf("RNV — reporte %s", report)
	if err := serviceslayer.SendEmail(te.db, te.cfg, te.cfg.NotificationEmail, subj, html); err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	preview := text
	if len(preview) > 400 {
		preview = preview[:400] + "…"
	}
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Reporte '%s' enviado por correo a %s (WhatsApp reservado a clientes/OTP)", report, te.cfg.NotificationEmail),
		"report":  report,
		"channel": "email",
		"preview": preview,
	}
}

func (te *toolExecutor) soloPanel() map[string]interface{} {
	return map[string]interface{}{"success": false, "error": "No enviado: los mensajes a clientes solo se preparan y aprueban desde el panel de RNV Manager"}
}

func (te *toolExecutor) pedirEmail(args map[string]interface{}) map[string]interface{} {
	to := strings.TrimSpace(strArg(args, "to"))
	if to != "" && strings.EqualFold(to, te.cfg.NotificationEmail) {
		return te.rnvSendEmail(args)
	}
	if te.external {
		return te.soloPanel()
	}
	subject, body := strArg(args, "subject"), strArg(args, "body")
	if to == "" || subject == "" || body == "" {
		return map[string]interface{}{"success": false, "error": "to, subject y body requeridos"}
	}
	return pedirAprobacion("¿Enviar este correo a "+to+"?", "*"+subject+"*\n\n"+body, func() map[string]interface{} {
		return te.rnvSendEmail(args)
	})
}

func (te *toolExecutor) pedirWhatsApp(args map[string]interface{}) map[string]interface{} {
	to, text := strings.TrimSpace(strArg(args, "to")), strArg(args, "text")
	if to == "" || text == "" {
		return te.rnvSendWhatsApp(args) // sin destino va por correo al admin
	}
	if te.external {
		return te.soloPanel()
	}
	return pedirAprobacion("¿Enviar este WhatsApp a "+to+"?", text, func() map[string]interface{} {
		args["force"] = true // la persona vio el número y lo aprobó
		return te.rnvSendWhatsApp(args)
	})
}

// pedirRecordatorio prepara el recordatorio de cobro de UN cliente y pregunta antes de enviarlo.
func (te *toolExecutor) pedirRecordatorio(args map[string]interface{}) map[string]interface{} {
	fallo := func(m string) map[string]interface{} {
		return map[string]interface{}{"success": false, "error": m}
	}
	if te.external {
		return te.soloPanel()
	}
	var cl models.Client
	if id := strArg(args, "clientId"); id != "" {
		if te.db.First(&cl, "id = ?", id).Error != nil {
			return fallo("cliente no encontrado")
		}
	} else if name := strings.TrimSpace(strArg(args, "clientName")); name != "" {
		var found []models.Client
		te.db.Where("name ILIKE ?", "%"+name+"%").Limit(6).Find(&found)
		if len(found) == 0 {
			return fallo("cliente no encontrado: " + name)
		}
		if len(found) > 1 {
			var names []string
			for _, f := range found {
				names = append(names, f.Name)
			}
			return fallo("hay varios clientes con ese nombre, indica cuál: " + strings.Join(names, ", "))
		}
		cl = found[0]
	} else {
		return fallo("indica a qué cliente; los recordatorios se aprueban uno por uno")
	}

	overdue, daysLate, amount := serviceslayer.ClientOverdueInfo(te.db, cl, time.Now())
	if !overdue || amount <= 0 {
		return fallo(cl.Name + " no está en mora")
	}
	ch := strings.ToLower(strArg(args, "channel"))
	wa := ch == "whatsapp" || ch == "wa"
	via, dest := "correo", strings.TrimSpace(derefStr(cl.Email))
	if wa {
		via, dest = "WhatsApp", strings.TrimSpace(derefStr(cl.Phone))
	}
	if dest == "" {
		return fallo(cl.Name + " no tiene " + map[bool]string{true: "teléfono", false: "correo"}[wa] + " registrado")
	}

	pregunta := fmt.Sprintf("¿Enviar a %s el recordatorio de cobro de $%.2f %s (%d días de atraso) por %s a %s?",
		cl.Name, amount, cl.Currency, daysLate, via, dest)
	id := cl.ID
	return pedirAprobacion(pregunta, "", func() map[string]interface{} {
		// Se vuelve a mirar: pudo pagar o cambiar el contacto mientras tanto
		var now models.Client
		if te.db.First(&now, "id = ?", id).Error != nil {
			return fallo("cliente no encontrado")
		}
		contacto := derefStr(now.Email)
		if wa {
			contacto = derefStr(now.Phone)
		}
		late, days, due := serviceslayer.ClientOverdueInfo(te.db, now, time.Now())
		if !late || due != amount || strings.TrimSpace(contacto) != dest {
			return fallo("los datos de " + now.Name + " cambiaron desde la pregunta; pídelo otra vez")
		}
		var err error
		if wa {
			err = serviceslayer.SendOverdueInvoiceWhatsApp(te.db, te.cfg, now, due, days)
		} else {
			err = serviceslayer.SendOverdueInvoiceEmail(te.db, te.cfg, now, due, days)
		}
		if err != nil {
			return fallo(err.Error())
		}
		serviceslayer.CreateNotification(te.db, "info", "Recordatorio enviado",
			"Aprobado y enviado a "+now.Name+" por "+via, models.JSON{
				"clientId": now.ID, "type": "overdue_email", "daysLate": days, "manual": true,
			})
		return map[string]interface{}{"success": true, "message": "Recordatorio enviado a " + now.Name + " por " + via}
	})
}

func (te *toolExecutor) rnvServiceHealth(args map[string]interface{}) map[string]interface{} {
	serviceID := strArg(args, "serviceId")
	serviceName := strArg(args, "serviceName")
	if serviceID != "" || serviceName != "" {
		if serviceID == "" {
			var svc models.Service
			if te.db.Where("name ILIKE ?", "%"+serviceName+"%").First(&svc).Error != nil {
				return map[string]interface{}{"success": false, "error": "servicio no encontrado"}
			}
			serviceID = svc.ID
		}
		res, err := serviceslayer.ProbeServiceNow(te.db, te.cfg, serviceID)
		if err != nil {
			return map[string]interface{}{"success": false, "error": err.Error()}
		}
		return map[string]interface{}{"success": true, "data": res}
	}
	results := serviceslayer.RunServiceHealthChecks(te.db, te.cfg)
	offline := make([]map[string]interface{}, 0)
	changed := 0
	for _, r := range results {
		if r.Changed {
			changed++
		}
		if !r.Online && r.Method != "skip" {
			offline = append(offline, map[string]interface{}{
				"serviceId": r.ServiceID, "name": r.ServiceName,
				"status": r.NewStatus, "url": r.URL, "vps": r.VPSName,
			})
		}
	}
	return map[string]interface{}{
		"success":      true,
		"message":      fmt.Sprintf("Revisados %d servicios — %d offline, %d cambios", len(results), len(offline), changed),
		"offline":      offline,
		"offlineCount": len(offline),
		"changed":      changed,
	}
}

func (te *toolExecutor) rnvListOfflineServices(args map[string]interface{}) map[string]interface{} {
	list, count := serviceslayer.ListOfflineServices(te.db)
	return map[string]interface{}{
		"success":  true,
		"count":    count,
		"services": list,
		"message":  fmt.Sprintf("%d servicios offline", count),
	}
}

func (te *toolExecutor) rnvCompleteTask(args map[string]interface{}) map[string]interface{} {
	id := strArg(args, "taskId")
	if id == "" {
		id = strArg(args, "id")
	}
	if id == "" {
		title := strArg(args, "title")
		if title == "" {
			return map[string]interface{}{"success": false, "error": "taskId o title requerido"}
		}
		var task models.ScheduledTask
		if te.db.Where("title ILIKE ? AND status = ?", "%"+title+"%", "pending").Order("scheduled_at desc").First(&task).Error != nil {
			return map[string]interface{}{"success": false, "error": "tarea no encontrada"}
		}
		id = task.ID
	}
	var task models.ScheduledTask
	if err := te.db.First(&task, "id = ?", id).Error; err != nil {
		return map[string]interface{}{"success": false, "error": "tarea no encontrada"}
	}
	if err := te.db.Model(&task).Update("status", "done").Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	return map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Tarea completada: %s", task.Title),
		"task":    map[string]interface{}{"id": task.ID, "title": task.Title, "status": "done"},
	}
}

func (te *toolExecutor) rnvTopology(args map[string]interface{}) map[string]interface{} {
	var clients []models.Client
	var vpsList []models.VPS
	var services []models.Service
	te.db.Where("is_active = true").Find(&clients)
	te.db.Preload("Client").Find(&vpsList)
	te.db.Preload("Client").Preload("VPS").Find(&services)

	clusters := make([]map[string]interface{}, 0, len(vpsList))
	for _, v := range vpsList {
		var svcs []models.Service
		for _, s := range services {
			if s.VpsID != nil && *s.VpsID == v.ID {
				svcs = append(svcs, s)
			}
		}
		clientName := ""
		if v.Client != nil {
			clientName = v.Client.Name
		}
		svcBrief := make([]map[string]interface{}, 0, len(svcs))
		for _, s := range svcs {
			cn := clientName
			if s.Client != nil {
				cn = s.Client.Name
			}
			svcBrief = append(svcBrief, map[string]interface{}{
				"name": s.Name, "type": s.Type, "status": s.Status,
				"monthlyCost": s.MonthlyCost, "client": cn,
			})
		}
		clusters = append(clusters, map[string]interface{}{
			"vps": v.Name, "ip": v.IPAddress, "client": clientName,
			"status": v.Status, "services": len(svcs), "serviceList": svcBrief,
		})
	}

	var revenue float64
	for _, c := range clients {
		revenue += serviceslayer.ClientChargeAmount(c)
	}

	return map[string]interface{}{
		"success": true,
		"totals": map[string]interface{}{
			"clients": len(clients), "vps": len(vpsList), "services": len(services),
			"monthlyRevenue": revenue,
		},
		"clusters": clusters,
	}
}

func (te *toolExecutor) rnvListCollaborators(args map[string]interface{}) map[string]interface{} {
	var users []models.User
	query := te.db.Where("role IN ('affiliate', 'collaborator') AND is_active = true")
	if err := query.Order("name asc").Find(&users).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}

	type collabInfo struct {
		ID                      string  `json:"id"`
		Name                    string  `json:"name"`
		Email                   string  `json:"email"`
		Phone                   string  `json:"phone"`
		Role                    string  `json:"role"`
		AssignedClientsCount    int64   `json:"assignedClientsCount"`
		TotalMonthlyCommission  float64 `json:"totalMonthlyCommission"`
		TotalImplementationPart float64 `json:"totalImplementationPart"`
	}

	list := make([]collabInfo, 0, len(users))
	for _, u := range users {
		var clientCount int64
		te.db.Model(&models.Client{}).Where("affiliate_id = ? AND is_active = true", u.ID).Count(&clientCount)

		var totalMonthly, totalImpl float64
		var clients []models.Client
		te.db.Where("affiliate_id = ? AND is_active = true", u.ID).Find(&clients)
		for _, cl := range clients {
			if cl.MonthlyFeeCollaborator > 0 {
				totalMonthly += cl.MonthlyFeeCollaborator
			}
			if cl.ImplementationFeeCollaborator > 0 {
				totalImpl += cl.ImplementationFeeCollaborator
			}
		}

		phone := ""
		if u.Phone != nil {
			phone = *u.Phone
		}

		list = append(list, collabInfo{
			ID:                      u.ID,
			Name:                    u.Name,
			Email:                   u.Email,
			Phone:                   phone,
			Role:                    u.Role,
			AssignedClientsCount:    clientCount,
			TotalMonthlyCommission:  totalMonthly,
			TotalImplementationPart: totalImpl,
		})
	}

	var pendingInvites []models.AffiliateInvite
	te.db.Where("used = false AND expires_at > ?", time.Now()).Order("created_at desc").Find(&pendingInvites)

	return map[string]interface{}{
		"success":             true,
		"count":               len(list),
		"collaborators":       list,
		"pendingInvitesCount": len(pendingInvites),
	}
}

func (te *toolExecutor) rnvListPartidas(args map[string]interface{}) map[string]interface{} {
	clientName := strArg(args, "client")
	collaboratorName := strArg(args, "collaborator")

	query := te.db.Where("is_active = true").Preload("Affiliate")
	if clientName != "" {
		query = query.Where("name ILIKE ?", "%"+clientName+"%")
	}

	var clients []models.Client
	if err := query.Order("name asc").Find(&clients).Error; err != nil {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}

	type partidaRow struct {
		ClientID                      string  `json:"clientId"`
		ClientName                    string  `json:"clientName"`
		Stage                         string  `json:"stage"`
		CollaboratorName              string  `json:"collaboratorName"`
		TotalImplementationFee        float64 `json:"totalImplementationFee"`
		ImplementationFeeCollaborator float64 `json:"implementationFeeCollaborator"`
		ImplementationFeeCompany      float64 `json:"implementationFeeCompany"`
		MonthlyFee                    float64 `json:"monthlyFee"`
		MonthlyFeeCollaborator        float64 `json:"monthlyFeeCollaborator"`
		MonthlyFeeCompany             float64 `json:"monthlyFeeCompany"`
	}

	rows := make([]partidaRow, 0, len(clients))
	for _, c := range clients {
		collabName := "Sin asignar"
		if c.Affiliate != nil && c.Affiliate.Name != "" {
			collabName = c.Affiliate.Name
		}
		if collaboratorName != "" && !strings.Contains(strings.ToLower(collabName), strings.ToLower(collaboratorName)) {
			continue
		}

		rows = append(rows, partidaRow{
			ClientID:                      c.ID,
			ClientName:                    c.Name,
			Stage:                         c.Stage,
			CollaboratorName:              collabName,
			TotalImplementationFee:        c.ImplementationFee,
			ImplementationFeeCollaborator: c.ImplementationFeeCollaborator,
			ImplementationFeeCompany:      c.ImplementationFeeCompany,
			MonthlyFee:                    c.MonthlyFee,
			MonthlyFeeCollaborator:        c.MonthlyFeeCollaborator,
			MonthlyFeeCompany:             c.MonthlyFeeCompany,
		})
	}

	return map[string]interface{}{
		"success":  true,
		"count":    len(rows),
		"partidas": rows,
	}
}

func (te *toolExecutor) rnvOpenApp(args map[string]interface{}) map[string]interface{} {
	appName := strArg(args, "appName")
	if appName == "" {
		appName = "Pizarra"
	}
	return map[string]interface{}{
		"success": true,
		"appName": appName,
		"message": fmt.Sprintf(":::open-app\n%s\n:::\n\nAbriendo **%s** en tu Mac...", appName, appName),
	}
}

// ── Helpers ─────────────────────────────────────────────────────────────────

func simplifyClients(clients []models.Client) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(clients))
	for _, c := range clients {
		out = append(out, simplifyClient(c))
	}
	return out
}

func simplifyClient(c models.Client) map[string]interface{} {
	return map[string]interface{}{
		"id": c.ID, "name": c.Name, "email": c.Email,
		"billingCycle": serviceslayer.ClientBillingCycle(c),
		"monthlyFee":   c.MonthlyFee, "annualFee": c.AnnualFee,
		"totalMonthlyCost": c.TotalMonthlyCost,
		"paymentDay":       c.PaymentDay, "paymentMonth": c.PaymentMonth,
		"isActive": c.IsActive, "companyName": c.CompanyName,
	}
}

func simplifyVPSList(list []models.VPS) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(list))
	for _, v := range list {
		out = append(out, map[string]interface{}{
			"id": v.ID, "name": v.Name, "ipAddress": v.IPAddress,
			"status": v.Status, "monthlyCost": v.MonthlyCost, "provider": v.Provider,
			"clientId": v.ClientID,
		})
	}
	return out
}

func simplifyServices(list []models.Service) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(list))
	for _, s := range list {
		out = append(out, map[string]interface{}{
			"id": s.ID, "name": s.Name, "type": s.Type, "status": s.Status,
			"monthlyCost": s.MonthlyCost, "vpsId": s.VpsID, "clientId": s.ClientID,
			"url": s.URL, "faviconUrl": s.FaviconURL,
		})
	}
	return out
}

func simplifyPayments(list []models.Payment) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(list))
	for _, p := range list {
		item := map[string]interface{}{
			"id": p.ID, "amount": p.Amount, "currency": p.Currency,
			"status": p.Status, "clientId": p.ClientID,
			"date": p.Date.Format("2006-01-02"), "notes": p.Notes,
		}
		if p.Client != nil {
			item["client"] = p.Client.Name
		}
		out = append(out, item)
	}
	return out
}

func simplifyProducts(products []map[string]interface{}) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(products))
	for _, p := range products {
		out = append(out, simplifyProduct(p))
	}
	return out
}

func simplifyProduct(p map[string]interface{}) map[string]interface{} {
	if p == nil {
		return nil
	}
	return map[string]interface{}{
		"id":               p["id"],
		"name":             p["name"],
		"sku":              p["default_code"],
		"list_price":       p["list_price"],
		"cost":             p["standard_price"],
		"qty_available":    p["qty_available"],
		"description_sale": p["description_sale"],
		"active":           p["active"],
		"type":             p["type"],
		"category":         relName(p["categ_id"]),
	}
}

func relName(v interface{}) string {
	arr, ok := v.([]interface{})
	if !ok || len(arr) < 2 {
		return ""
	}
	if s, ok := arr[1].(string); ok {
		return s
	}
	return fmt.Sprintf("%v", arr[1])
}

func ptrStr(c *models.Client) string {
	if c == nil {
		return ""
	}
	return c.Name
}

func strArg(args map[string]interface{}, key string) string {
	if args == nil {
		return ""
	}
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprintf("%v", t)
	}
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func intArg(args map[string]interface{}, key string, def int) int {
	if args == nil {
		return def
	}
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case json.Number:
		i, _ := t.Int64()
		return int(i)
	default:
		return def
	}
}

func boolArg(args map[string]interface{}, key string, def bool) bool {
	if args == nil {
		return def
	}
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	default:
		return def
	}
}

func toFloat(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	default:
		return 0
	}
}
