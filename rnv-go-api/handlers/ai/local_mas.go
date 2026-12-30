package ai

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

var zonaRD = time.FixedZone("RD", -4*3600)

func localAyuda(_ *pedido) string {
	return "Le puedo decir quién debe, qué está caído, los próximos cobros, los pagos recibidos, cómo van las cuentas y cuánto vendió un negocio en su Odoo.\n\n" +
		"También puedo *crear, cambiar o borrar* clientes, cobros, pagos, tareas y servicios, reiniciar un servicio y escribirle a un cliente. Hábleme normal y corríjame si hace falta: antes de cambiar o enviar algo, siempre le pido confirmar." +
		botones("¿Quién me debe?", "Anota un pago", "Crea una tarea", "Cambia la cuota de un cliente", "¿Qué se ha cambiado?")
}

// ── Encontrar de quién se habla ─────────────────────────────────────────────

// parecidos deja los que tienen todas las palabras; si uno se llama exactamente así, solo ese.
func parecidos[T any](todos []T, q string, nombre func(T) string) []T {
	q = normalizeMsg(q)
	ws := strings.Fields(q)
	var out []T
	for _, x := range todos {
		n := normalizeMsg(nombre(x))
		if n == q {
			return []T{x}
		}
		ok := len(ws) > 0
		for _, w := range ws {
			ok = ok && strings.Contains(n, w)
		}
		if ok {
			out = append(out, x)
		}
	}
	return out
}

// cual exige uno solo; si no, deja hecha la pregunta con los nombres para tocar.
func cual[T any](p *pedido, todos []T, q, que, dato string, nombre func(T) string) (T, string) {
	var nada T
	if q == "" {
		return nada, p.falta(dato, "¿De cuál "+que+" me habla?")
	}
	r := parecidos(todos, q, nombre)
	if len(r) == 0 {
		r = cercanos(todos, q, nombre)
	}
	if len(r) == 1 {
		return r[0], ""
	}
	if len(r) == 0 {
		return nada, p.falta(dato, "No encontré un "+que+" llamado «"+q+"». ¿Cómo se llama?")
	}
	var l []string
	for _, x := range r {
		l = append(l, nombre(x))
	}
	if len(l) > 8 {
		return nada, p.falta(dato, fmt.Sprintf("Hay %d parecidos a «%s». Escríbame el nombre más completo.", len(l), q))
	}
	return nada, p.falta(dato, "Hay varios parecidos. ¿Cuál?", l...)
}

func (p *pedido) cliente() (models.Client, string) {
	usa := func(c models.Client) (models.Client, string) {
		p.sigue.Cliente = c.ID
		return c, ""
	}
	if p.Nombre == "" && p.pagina != nil {
		return usa(*p.pagina)
	}
	if p.Nombre == "" && p.vieneDe != "" {
		var c models.Client
		if p.te.db.First(&c, "id = ?", p.vieneDe).Error == nil {
			return usa(c)
		}
	}
	vivos := activos(p.te.db, "")
	if p.Nombre != "" && len(parecidos(vivos, p.Nombre, nombreCliente)) == 0 && len(cercanos(vivos, p.Nombre, nombreCliente)) == 0 {
		// Puede ser uno desactivado
		var todos []models.Client
		p.te.db.Order("name asc").Find(&todos)
		vivos = todos
	}
	c, q := cual(p, vivos, p.Nombre, "cliente", "nombre", nombreCliente)
	if q != "" {
		return c, q
	}
	return usa(c)
}

func (p *pedido) servicio(q, dato string) (models.Service, string) {
	var ss []models.Service
	p.te.db.Preload("VPS").Preload("Client").Order("name asc").Find(&ss)
	if q == "" && p.paginaServicio != "" {
		for _, s := range ss {
			if s.ID == p.paginaServicio {
				return s, ""
			}
		}
	}
	return cual(p, ss, q, "servicio", dato, func(s models.Service) string { return s.Name })
}

// ── Consultas ───────────────────────────────────────────────────────────────

func localFicha(p *pedido) string {
	if p.Nombre == "" && (p.pagina == nil || strings.Contains(p.msg, "clientes")) {
		return localClientes(p.te.db, "")
	}
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	out := fichaDe(p.te.db, c)
	if v := derefStr(c.Phone); v != "" {
		out += "\n• Teléfono: " + v
	}
	if v := derefStr(c.Email); v != "" {
		out += "\n• Correo: " + v
	}
	if v := derefStr(c.Notes); v != "" {
		out += "\n• Notas: " + cortaRunas(v, 160)
	}
	var chs []models.ClientCharge
	p.te.db.Where("client_id = ? AND activo = true", c.ID).Order("created_at asc").Find(&chs)
	if len(chs) > 1 {
		for _, x := range chs {
			out += "\n• Cobro: " + nombreCobro(x)
		}
	}
	var ss []models.Service
	p.te.db.Where("client_id = ?", c.ID).Order("name asc").Find(&ss)
	var l []string
	for _, s := range ss {
		l = append(l, s.Name+" ("+estado(s.Status)+")")
	}
	if len(l) > 0 {
		out += "\n• Servicios: " + strings.Join(l, ", ")
	}
	if !c.IsActive {
		return out + botones("Reactiva a "+c.Name)
	}
	return out + botones("Anota un pago de "+c.Name, "Pagos de "+c.Name, "Cambia la cuota de "+c.Name)
}

// periodo dice el tramo que pidió la persona; vacío si no pidió ninguno.
func periodo(msg string) (clave, dicho string) {
	switch {
	case strings.Contains(msg, "mes pasado"):
		return "mespasado", "el mes pasado"
	case strings.Contains(msg, "ayer"):
		return "ayer", "ayer"
	case strings.Contains(msg, "semana"):
		return "semana", "esta semana"
	case strings.Contains(msg, "mes"):
		return "mes", "este mes"
	case strings.Contains(msg, "hoy"):
		return "hoy", "hoy"
	}
	return "", ""
}

func localPagos(p *pedido) string {
	q := p.te.db.Preload("Client").Order("date desc").Limit(60)
	titulo := "Últimos pagos"
	if k, d := periodo(p.msg); k != "" {
		a, b := fleetPeriod(k)
		q = q.Where("(date AT TIME ZONE 'America/Santo_Domingo')::date BETWEEN ? AND ?", a, b)
		titulo = "Pagos de " + strings.TrimPrefix(d, "de ")
	}
	if p.Nombre != "" {
		c, pregunta := p.cliente()
		if pregunta != "" {
			return pregunta
		}
		q, titulo = q.Where("client_id = ?", c.ID), titulo+" de "+c.Name
	}
	var ps []models.Payment
	q.Find(&ps)
	if len(ps) == 0 {
		return "No hay pagos anotados con eso."
	}
	tot, l := map[string]float64{}, []string{}
	for _, x := range ps {
		n := "sin cliente"
		if x.Client != nil {
			n = x.Client.Name
		}
		if x.Status == "completed" {
			tot[x.Currency] += x.Amount
		}
		l = append(l, fmt.Sprintf("%s: *%s*, %.2f %s", x.Date.In(zonaRD).Format("02/01/2006"), n, x.Amount, x.Currency))
	}
	var t []string
	for k, v := range tot {
		t = append(t, fmt.Sprintf("%.2f %s", v, k))
	}
	return lista(fmt.Sprintf("%s (%s):", titulo, strings.Join(t, " y ")), l)
}

func localFinanzas(p *pedido) string {
	// Cada moneda por separado, y lo anual repartido en 12
	mes := map[string]float64{}
	for _, c := range activos(p.te.db, "") {
		m := serviceslayer.ClientChargeAmount(c)
		if serviceslayer.ClientBillingCycle(c) == serviceslayer.BillingCycleAnnual {
			m /= 12
		}
		cur := c.Currency
		if cur == "" {
			cur = "USD"
		}
		mes[cur] += m
	}
	var gasto float64
	p.te.db.Model(&models.VPS{}).Select("COALESCE(SUM(monthly_cost),0)").Scan(&gasto)
	var l []string
	for _, k := range []string{"USD", "DOP"} {
		if mes[k] > 0 {
			l = append(l, fmt.Sprintf("Cuotas de clientes: %.2f %s al mes", mes[k], k))
		}
	}
	l = append(l, fmt.Sprintf("Servidores: %.2f USD al mes", gasto))
	return lista("Así están las cuentas fijas:", l) + "\n\nLo anual está repartido en 12 meses. No incluye otros gastos.\n\n" + localDeudas(p.te.db, "")
}

var dominioRe = regexp.MustCompile(`(?i)\b(?:https?://)?((?:[a-z0-9-]+\.)+[a-z]{2,})(?:/\S*)?`)

func localPagina(p *pedido) string {
	host := ""
	if m := dominioRe.FindStringSubmatch(p.mensaje); m != nil {
		host = m[1]
	} else if p.Nombre != "" {
		s, pregunta := p.servicio(p.Nombre, "nombre")
		if pregunta != "" {
			return pregunta
		}
		if m := dominioRe.FindStringSubmatch(derefStr(s.URL)); m != nil {
			host = m[1]
		} else {
			return s.Name + " no tiene dirección anotada. Estado: " + estado(s.Status) + "."
		}
	}
	if host == "" {
		return p.falta("nombre", "¿Qué página reviso? Escríbame la dirección, por ejemplo renace.tech.")
	}
	r := serviceslayer.ProbeURLWithDB(p.te.db, "https://"+host)
	out := "*" + host + "* no abre en este momento."
	if r.Reachable {
		out = fmt.Sprintf("*%s* abre bien (respuesta %d).", host, r.StatusCode)
		if r.StatusCode >= 500 {
			out = fmt.Sprintf("*%s* contesta, pero con error (%d).", host, r.StatusCode)
		}
	}
	if r.MatchedVPSName != "" {
		out += " Está en el servidor " + r.MatchedVPSName + "."
	}
	return out
}

func localVentas(p *pedido) string {
	k, d := periodo(p.msg)
	if k == "" {
		k, d = "hoy", "hoy"
	}
	res := p.te.fleet("ventas", map[string]interface{}{"instancia": strings.ReplaceAll(normalizeMsg(p.Nombre), " ", ""), "periodo": k})
	rows, _ := res["servidores"].([]serviceslayer.FleetResult)
	type venta struct {
		Cantidad int     `json:"cantidad"`
		Total    float64 `json:"total"`
	}
	var l, fallan []string
	for _, r := range rows {
		if r.Error != "" {
			fallan = append(fallan, r.Server)
			continue
		}
		var m map[string]map[string]venta
		if json.Unmarshal(r.Data, &m) != nil {
			continue
		}
		for inst, v := range m {
			if len(v) == 0 && p.Nombre == "" {
				continue
			}
			var t []string
			if c, ok := v["caja"]; ok {
				t = append(t, fmt.Sprintf("caja %.2f (%d ventas)", c.Total, c.Cantidad))
			}
			if c, ok := v["facturas"]; ok {
				t = append(t, fmt.Sprintf("facturas %.2f (%d)", c.Total, c.Cantidad))
			}
			if len(t) == 0 {
				t = []string{"sin ventas"}
			}
			l = append(l, "*"+inst+"*: "+strings.Join(t, ", "))
		}
	}
	out := "No encontré ventas de " + d + "."
	if len(l) > 0 {
		out = lista("Ventas de "+d+":", ordena(l))
		out += "\n\nUna venta de caja con factura sale en las dos partes; no las sume."
	}
	if len(fallan) > 0 {
		out += "\n\nNo pude entrar a: " + strings.Join(fallan, ", ") + "."
	}
	return out
}

func localColaboradores(p *pedido) string {
	var us []models.User
	p.te.db.Where("role IN ('affiliate','collaborator') AND is_active = true").Order("name asc").Find(&us)
	if p.Nombre != "" {
		us = parecidos(us, p.Nombre, func(u models.User) string { return u.Name })
	}
	if len(us) == 0 {
		return "No encontré colaboradores activos."
	}
	var l []string
	for _, u := range us {
		var cs []models.Client
		p.te.db.Where("affiliate_id = ? AND is_active = true", u.ID).Find(&cs)
		mes := map[string]float64{}
		for _, c := range cs {
			mes[c.Currency] += c.MonthlyFeeCollaborator
		}
		t := fmt.Sprintf("*%s*: %s", u.Name, plural(int64(len(cs)), "cliente", "clientes"))
		for k, v := range mes {
			if v > 0 {
				t += fmt.Sprintf(", le tocan %.2f %s al mes", v, k)
			}
		}
		l = append(l, t)
	}
	return lista("Colaboradores:", l)
}

func localContacto(p *pedido) string {
	if p.Nombre == "" {
		return p.falta("nombre", "¿A quién busco?")
	}
	cs, err := serviceslayer.FetchWhatsAppContacts(p.te.db, p.te.cfg, p.Nombre, 8)
	if err != nil {
		return "No pude abrir la libreta de WhatsApp ahora."
	}
	var l []string
	for _, c := range cs {
		n := c.Name
		if n == "" {
			n = c.PushName
		}
		l = append(l, "*"+n+"*: "+c.Number)
	}
	if len(l) == 0 {
		return "No encontré a " + p.Nombre + " en la libreta de WhatsApp."
	}
	return lista("En WhatsApp encontré:", l)
}

func ordena(l []string) []string {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j] < l[j-1]; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
	return l
}

// ── Cambios: siempre con Confirmar ──────────────────────────────────────────

func (p *pedido) pide(pregunta, detalle, funcion string, args map[string]interface{}) string {
	r := pedirAprobacion(pregunta, detalle, func() map[string]interface{} {
		te := *p.te
		te.aprobado = true
		return asToolResultMap(te.execute(funcion, args).Result)
	})
	if q, _ := r["pregunta"].(string); q != "" {
		return q
	}
	return "No pude prepararlo. No cambié nada."
}

var numeroRe = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)

// montoDicho acepta el monto solo si la persona lo escribió.
func (p *pedido) montoDicho() float64 {
	if p.Monto > 0 && contieneNumero(p.msg, p.Monto) {
		return p.Monto
	}
	return 0
}

func (p *pedido) moneda(def string) string {
	switch {
	case regexp.MustCompile(`\b(dolar|dolares|usd|us\$)`).MatchString(p.msg):
		return "USD"
	case regexp.MustCompile(`\b(pesos?|dop|rd)\b|rd\$`).MatchString(p.msg):
		return "DOP"
	}
	return normalizeCurrency(def)
}

func hacePago(p *pedido) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	m, l := p.montoDicho(), []string{}
	if m == 0 {
		if m = serviceslayer.ClientChargeAmount(c); m <= 0 {
			return p.falta("monto", "¿De cuánto fue el pago de "+c.Name+"?")
		}
		l = append(l, "No me dijo el monto, así que puse su cuota.")
	}
	p.Monto = m
	cur, ahora := p.moneda(c.Currency), time.Now().In(zonaRD)
	fecha, cuando := ahora, "de hoy"
	if f, ok := fechaPasada(p.msg, ahora); ok && f.Format("2006-01-02") != ahora.Format("2006-01-02") {
		fecha, cuando = f, "del "+f.Format("02/01/2006")
	}
	metodo := p.metodo()
	if metodo != "" {
		l = append(l, "• Forma de pago: "+metodo)
	}
	// Avisa si parece repetido
	var ya models.Payment
	if p.te.db.Where("client_id = ? AND status = 'completed' AND date >= ?", c.ID, serviceslayer.ClientPeriodStart(c, fecha)).Order("date desc").First(&ya).Error == nil {
		l = append(l, "⚠️ Ya tiene un pago de "+nombrePago(ya)+". Confirme solo si es otro.")
	}
	x := models.Payment{ClientID: c.ID, Amount: m, Currency: cur, Date: fecha, Status: "completed", Type: "monthly",
		PaymentMethod: orDefecto(metodo, "transferencia"), BillingCycle: serviceslayer.ClientBillingCycle(c)}
	return p.confirma(fmt.Sprintf("¿Anoto un pago de %s de %s con fecha %s?", plata(m, cur), c.Name, cuando), l,
		fmt.Sprintf("Pago de %s anotado para %s.", plata(m, cur), c.Name), "CREATE", "payment", func(tx *gorm.DB) error {
			n := x
			return tx.Create(&n).Error
		})
}

func haceTarea(p *pedido) string {
	t := strings.TrimSpace(p.Texto)
	if t == "" {
		return p.falta("texto", "¿Qué hay que hacer, y para cuándo?")
	}
	cuando, ok := p.fecha()
	if !ok {
		return p.falta("cuando", "¿Para cuándo es «"+sinFecha(t)+"»?", "Mañana a las 9 de la mañana", "El lunes a las 9 de la mañana", "En 7 días")
	}
	t = sinFecha(t)
	r := []rune(t)
	t = strings.ToUpper(string(r[:1])) + string(r[1:])
	args := map[string]interface{}{"title": t, "date": cuando.Format("2006-01-02T15:04"), "type": "reminder"}
	if p.Nombre != "" {
		if r := parecidos(activos(p.te.db, ""), p.Nombre, nombreCliente); len(r) == 1 {
			args["clientId"] = r[0].ID
		}
	}
	return p.pide(fmt.Sprintf("¿Creo la tarea «%s» para el %s?", t, cuando.Format("02/01/2006 a las 3:04 PM")), "", "rnv_schedule_task", args)
}

func cierraTarea(p *pedido) string {
	t, pregunta := p.tarea()
	if pregunta != "" {
		return pregunta
	}
	return p.pide("¿Marco como hecha la tarea «"+t.Title+"»?", "", "rnv_complete_task", map[string]interface{}{"taskId": t.ID})
}

func haceCliente(p *pedido) string {
	if p.Nombre == "" {
		return p.falta("nombre", "¿Cómo se llama el cliente nuevo?")
	}
	if r := parecidos(activos(p.te.db, ""), p.Nombre, func(c models.Client) string { return c.Name }); len(r) == 1 && normalizeMsg(r[0].Name) == normalizeMsg(p.Nombre) {
		return "Ya hay un cliente llamado " + r[0].Name + "."
	}
	m, cur := p.montoDicho(), p.moneda("USD")
	c := models.Client{Name: p.Nombre, IsActive: true, Currency: cur, PaymentDay: 1, PaymentMonth: 1, Stage: "activo", BillingCycle: serviceslayer.BillingCycleMonthly, MonthlyFee: m, MonthlyFeeCompany: m}
	ciclo, t := "mensual", "al mes"
	if p.ciclo() == "anual" {
		ciclo, t, c.BillingCycle, c.AnnualFee, c.MonthlyFee, c.PaymentMonth = "anual", "al año", serviceslayer.BillingCycleAnnual, m, 0, int(time.Now().In(zonaRD).Month())
	}
	if d, ok := p.dia(""); ok {
		c.PaymentDay = d
	}
	l := []string{"• Sin cuota por ahora."}
	if m > 0 {
		l = []string{fmt.Sprintf("• Cuota: %s %s, día %d", plata(m, cur), t, c.PaymentDay)}
	}
	if v := telefonoDicho(p.mensaje); v != "" {
		c.Phone, l = &v, append(l, "• Teléfono: "+v)
	}
	if v := correoRe.FindString(p.mensaje); v != "" {
		c.Email, l = &v, append(l, "• Correo: "+v)
	}
	return p.confirma("¿Agrego el cliente "+p.Nombre+"?", l, "Cliente "+p.Nombre+" agregado.", "CREATE", "client", func(tx *gorm.DB) error {
		n := c
		if err := tx.Create(&n).Error; err != nil {
			return err
		}
		if m <= 0 {
			return nil
		}
		ch := models.ClientCharge{ClientID: n.ID, Concepto: "Cuota de servicio " + ciclo, Monto: m, MontoRenace: m, Moneda: cur, Ciclo: ciclo, DiaCobro: n.PaymentDay, MetodoPago: "transferencia", Activo: true}
		if ciclo == "anual" {
			ch.Meses = strconv.Itoa(n.PaymentMonth)
		}
		return tx.Create(&ch).Error
	})
}

var (
	correoRe   = regexp.MustCompile(`[\w.+-]+@[\w-]+(?:\.[\w-]+)+`)
	telefonoRe = regexp.MustCompile(`\+?1?[\s(-]*[2-9]\d{2}[\s).-]*\d{3}[\s.-]*\d{4}\b`)
	diaPagoRe  = regexp.MustCompile(`(?:\bdias?(?: de (?:pago|cobro))?(?:\b.*?\b(?:al|el|los|a))?|\b(?:paga|pague|pagan|pagar|pagando|cobra|cobrale|cobre|mejor|era|son|sea|no) (?:todos )?(?:el|los|cada)(?: dias?)?) (\d{1,2})\b`)
)

func telefonoDicho(s string) string {
	n := regexp.MustCompile(`\D`).ReplaceAllString(telefonoRe.FindString(s), "")
	if len(n) == 10 {
		n = "1" + n
	}
	if len(n) != 11 {
		return ""
	}
	return n
}

func asignaServicio(p *pedido) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	s, pregunta := p.servicio(p.Otro, "otro")
	if pregunta != "" {
		return pregunta
	}
	d := []string{}
	if s.Client != nil {
		if s.Client.ID == c.ID {
			return s.Name + " ya es de " + c.Name + "."
		}
		d = append(d, "Ahora lo tiene "+s.Client.Name+".")
	}
	return p.confirma("¿Le asigno el servicio "+s.Name+" a "+c.Name+"?", d, "Servicio "+s.Name+" asignado a "+c.Name+".", "UPDATE", "service", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.Service{}).Where("id = ?", s.ID).Update("client_id", c.ID))
	}, c.ID, derefStr(s.ClientID))
}

func reinicia(p *pedido) string {
	s, pregunta := p.servicio(p.Nombre, "nombre")
	if pregunta != "" {
		return pregunta
	}
	if s.VPS == nil {
		return s.Name + " no tiene servidor anotado, así que no lo puedo reiniciar desde aquí."
	}
	return p.pide("¿Reinicio "+s.Name+" en el servidor "+s.VPS.Name+"?", "Dejará de funcionar unos segundos mientras vuelve.", "rnv_service_control", map[string]interface{}{"serviceId": s.ID, "action": "restart"})
}

// respuesta saca la pregunta de confirmar o el motivo de un resultado de herramienta.
func respuesta(r map[string]interface{}) string {
	if q, _ := r["pregunta"].(string); q != "" {
		return q
	}
	e, _ := r["error"].(string)
	return "No envié nada: " + e + "."
}

func recuerdaCobro(p *pedido) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	canal := "whatsapp"
	if strings.Contains(p.msg, "correo") || strings.Contains(p.msg, "email") {
		canal = "email"
	}
	return respuesta(p.te.pedirRecordatorio(map[string]interface{}{"clientId": c.ID, "channel": canal}))
}

func (p *pedido) mensajePara(que string, dato func(models.Client) *string) (models.Client, string, string) {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return c, "", pregunta
	}
	v := strings.TrimSpace(derefStr(dato(c)))
	if v == "" {
		return c, "", c.Name + " no tiene " + que + " anotado." + botones("Cambia el "+que+" de "+c.Name)
	}
	if strings.TrimSpace(p.Texto) == "" {
		return c, "", p.falta("texto", "¿Qué le escribo a "+c.Name+"?")
	}
	return c, v, ""
}

func escribeWhatsApp(p *pedido) string {
	_, v, pregunta := p.mensajePara("teléfono", func(c models.Client) *string { return c.Phone })
	if pregunta != "" {
		return pregunta
	}
	return respuesta(p.te.pedirWhatsApp(map[string]interface{}{"to": v, "text": p.Texto}))
}

func escribeCorreo(p *pedido) string {
	_, v, pregunta := p.mensajePara("correo", func(c models.Client) *string { return c.Email })
	if pregunta != "" {
		return pregunta
	}
	return respuesta(p.te.pedirEmail(map[string]interface{}{"to": v, "subject": "Mensaje de Renace", "body": p.Texto}))
}

// ── Fechas como se dicen ────────────────────────────────────────────────────

var (
	mesesRD  = []string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
	diasRD   = []string{"domingo", "lunes", "martes", "miercoles", "jueves", "viernes", "sabado"}
	fechaNum = regexp.MustCompile(`\b(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?\b`)
	fechaMes = regexp.MustCompile(`\b(\d{1,2}) de (` + strings.Join(mesesRD, "|") + `)(?: (?:de|del) (\d{4}))?`)
	fechaDia = regexp.MustCompile(`\bdia (\d{1,2})\b`)
	enTantos = regexp.MustCompile(`\b(?:en|dentro de) (\d{1,3}) (minuto|hora|dia|semana)s?\b`)
	horaRe   = regexp.MustCompile(`\b(?:a las?|a la) (\d{1,2})(?::(\d{2}))?\s*(am|pm|a\.? ?m\.?|p\.? ?m\.?|de la (?:manana|tarde|noche))?`)
)

// fechaDicha entiende «mañana a las 3», «el lunes», «el 5 de enero», «15/01», «en 2 horas». Sin hora: 9 de la mañana.
func fechaDicha(msg string, ahora time.Time) (time.Time, bool) {
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 0, 0, 0, 0, ahora.Location())
	if m := enTantos.FindStringSubmatch(msg); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch m[2] {
		case "minuto":
			return ahora.Add(time.Duration(n) * time.Minute), true
		case "hora":
			return ahora.Add(time.Duration(n) * time.Hour), true
		case "semana":
			n *= 7
		}
		return conHora(msg, hoy.AddDate(0, 0, n)), true
	}
	fija := func(a, m, d string) (time.Time, bool) {
		mes, _ := strconv.Atoi(m)
		dia, _ := strconv.Atoi(d)
		anio, _ := strconv.Atoi(a)
		sinAnio := anio == 0
		if sinAnio {
			anio = hoy.Year()
		}
		t := time.Date(anio, time.Month(mes), dia, 0, 0, 0, 0, hoy.Location())
		if mes < 1 || mes > 12 || t.Day() != dia {
			return t, false
		}
		if sinAnio && t.Before(hoy) {
			t = t.AddDate(1, 0, 0)
		}
		return conHora(msg, t), !t.Before(hoy)
	}
	if m := fechaMes.FindStringSubmatch(msg); m != nil {
		for i, n := range mesesRD {
			if n == m[2] {
				return fija(m[3], strconv.Itoa(i+1), m[1])
			}
		}
	}
	if m := fechaNum.FindStringSubmatch(msg); m != nil {
		return fija(m[3], m[2], m[1])
	}
	sinHora := horaRe.ReplaceAllString(msg, " ")
	switch {
	case strings.Contains(sinHora, "pasado manana"):
		return conHora(msg, hoy.AddDate(0, 0, 2)), true
	case strings.Contains(sinHora, "manana"):
		return conHora(msg, hoy.AddDate(0, 0, 1)), true
	}
	for i, n := range diasRD {
		if regexp.MustCompile(`\b` + n + `\b`).MatchString(msg) {
			d := (i - int(hoy.Weekday()) + 7) % 7
			if d == 0 {
				d = 7
			}
			return conHora(msg, hoy.AddDate(0, 0, d)), true
		}
	}
	if m := fechaDia.FindStringSubmatch(msg); m != nil {
		dia, _ := strconv.Atoi(m[1])
		for i := 0; i < 3; i++ {
			t := time.Date(hoy.Year(), hoy.Month()+time.Month(i), dia, 0, 0, 0, 0, hoy.Location())
			if t.Day() == dia && !t.Before(hoy) {
				return conHora(msg, t), true
			}
		}
		return hoy, false
	}
	if strings.Contains(msg, "hoy") || strings.Contains(msg, "esta tarde") || strings.Contains(msg, "esta noche") || horaRe.MatchString(msg) {
		t := conHora(msg, hoy)
		if !horaRe.MatchString(msg) {
			t = ahora.Add(time.Hour)
		}
		return t, t.After(ahora)
	}
	return hoy, false
}

func conHora(msg string, d time.Time) time.Time {
	h, min := 9, 0
	if m := horaRe.FindStringSubmatch(msg); m != nil {
		h, _ = strconv.Atoi(m[1])
		min, _ = strconv.Atoi(m[2])
		tarde := strings.HasPrefix(m[3], "p") || strings.HasSuffix(m[3], "tarde") || strings.HasSuffix(m[3], "noche")
		// Sin decir mañana o tarde, de 1 a 6 se entiende de la tarde
		if h < 12 && (tarde || (m[3] == "" && h >= 1 && h <= 6)) {
			h += 12
		}
		if h == 12 && (strings.HasPrefix(m[3], "a") || strings.HasSuffix(m[3], "manana")) {
			h = 0
		}
		if h > 23 || min > 59 {
			h, min = 9, 0
		}
	}
	return time.Date(d.Year(), d.Month(), d.Day(), h, min, 0, 0, d.Location())
}

var colaFecha = regexp.MustCompile(`(?:[\s,]+(?:para|el|la|los|este|esta|proximo|proxima|por la|en la|de la|pasado|manana|hoy|tarde|noche|am|pm|a\.m\.?|p\.m\.?|a las? \d{1,2}(?::\d{2})?|(?:dia )?\d{1,2} de (?:` + strings.Join(mesesRD, "|") + `)(?: (?:de|del) \d{4})?|dia \d{1,2}|\d{1,2}[/-]\d{1,2}(?:[/-]\d{4})?|(?:en|dentro de) \d{1,3} (?:minuto|hora|dia|semana)s?|` + strings.Join(diasRD, "|") + `))+[\s.]*$`)

// sinFecha quita del título la fecha que va al final: ya queda anotada aparte.
func sinFecha(t string) string {
	t = strings.TrimSpace(t)
	r, n := []rune(t), normalizeMsg(t)
	i := colaFecha.FindStringIndex(n)
	if i == nil || i[0] == 0 || len([]rune(n)) != len(r) {
		return t
	}
	return string(r[:len([]rune(n[:i[0]]))])
}

// diaDePago busca «paga los 20», «día 15»… y no confunde «paga los 20 dólares».
func diaDePago(msg string) string {
	m := diaPagoRe.FindStringSubmatchIndex(msg)
	if m == nil {
		return ""
	}
	if r := strings.TrimSpace(msg[m[1]:]); regexp.MustCompile(`^(?:%|\.\d|,\d|mil\b|k\b|dolar|peso|usd|dop|rd|us\b)`).MatchString(r) {
		return ""
	}
	return msg[m[2]:m[3]]
}
