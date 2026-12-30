package ai

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

// Editar, borrar y crear desde el asistente. La IA solo dice qué cosa y qué dato;
// aquí se busca el registro, se comprueba cada valor contra lo que la persona escribió,
// y la tarjeta enseña cómo está y cómo queda. Nada se guarda sin Confirmar.

type cambio struct {
	Campo string `json:"campo"`
	Valor string `json:"valor"`
}

var errCambio = errors.New("los datos cambiaron desde la pregunta; pídamelo otra vez")

// confirma prepara la tarjeta. Al confirmar, guarda todo junto y lo deja en el historial.
func (p *pedido) confirma(pregunta string, lineas []string, listo, accion, entidad string, guarda func(tx *gorm.DB) error, despues ...string) string {
	db, actor, ip := p.te.db, p.actor, p.ip
	clientes := []string{}
	for _, id := range despues {
		if id != "" {
			clientes = append(clientes, id)
		}
	}
	r := pedirAprobacion(pregunta, strings.Join(lineas, "\n"), func() map[string]interface{} {
		if err := db.Transaction(guarda); err != nil {
			if errors.Is(err, errCambio) {
				return map[string]interface{}{"success": false, "error": err.Error()}
			}
			log.Printf("[AI] no se guardó %s %s: %v", accion, entidad, err)
			return map[string]interface{}{"success": false, "error": "no se pudo guardar y todo quedó como estaba"}
		}
		for _, id := range clientes {
			serviceslayer.RecalculateClientCost(db, id)
		}
		serviceslayer.LogAuditWithEmail(db, accion, entidad, "Con el asistente: "+listo, models.JSON{"detalle": lineas, "asistente": true}, ip, actor)
		return map[string]interface{}{"success": true, "message": listo}
	})
	if q, _ := r["pregunta"].(string); q != "" {
		return q
	}
	return "No pude prepararlo. No cambié nada."
}

// igual exige que la fila siga ahí y que se haya tocado exactamente una.
func igual(r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return errCambio
	}
	return nil
}

func linea(que, antes, ahora string) string {
	if antes == "" {
		antes = "sin anotar"
	}
	return fmt.Sprintf("• %s: %s → *%s*", que, antes, ahora)
}

func plata(v float64, cur string) string {
	if cur == "" {
		cur = "USD"
	}
	return fmt.Sprintf("%.2f %s", v, cur)
}

// ── Comprobar cada valor ────────────────────────────────────────────────────

var (
	subeRe   = regexp.MustCompile(`\b(sub[ea]\w*|aument\w+|increment\w+|sumale)\b`)
	bajaRe   = regexp.MustCompile(`\b(baj[ae]\w*|rebaj\w+|descuent\w+|reduc\w+|restale)\b`)
	hastaRe  = regexp.MustCompile(`\b(?:a|en|hasta) (?:rd\$ ?|us\$ ?|\$ ?)?\d`)
	cientoRe = regexp.MustCompile(`\d\s*(?:%|por ciento)`)
	quitaRe  = regexp.MustCompile(`\b(quita\w*|sin|ninguno|ninguna|nadie|borra\w*|elimina\w*|vacio|vacia|suelta\w*)\b`)
)

// numero acepta la cantidad solo si la persona la escribió. «Súbele 10» y «bájale 5%» parten de lo que había.
func (p *pedido) numero(valor string, viejo float64) (float64, bool) {
	ns := numeros(normalizeMsg(valor))
	if len(ns) == 0 || !contieneNumero(p.msg, ns[0]) {
		if quitaRe.MatchString(p.msg) && len(numeros(p.msg)) == 0 {
			return 0, true
		}
		return 0, false
	}
	n, m := ns[0], p.nuevoMsg()
	if hastaRe.MatchString(m) || !contieneNumero(m, n) {
		return n, true
	}
	d := n
	if cientoRe.MatchString(m) {
		d = viejo * n / 100
	}
	switch {
	case subeRe.MatchString(m):
		return viejo + d, true
	case bajaRe.MatchString(m):
		return viejo - d, viejo-d >= 0
	}
	return n, true
}

// palabra devuelve el texto si la persona lo escribió de verdad.
func (p *pedido) palabra(valor string) string {
	return strings.Trim(dicho(valor, p.msg), " .,;")
}

func (p *pedido) monedaDicha() string {
	if a, b := p.moneda("USD"), p.moneda("DOP"); a == b {
		return a
	}
	return ""
}

func (p *pedido) ciclo() string {
	for _, x := range [][2]string{{`trimestral|cada (3|tres) meses`, "trimestral"}, {`semestral|cada (6|seis) meses`, "semestral"},
		{`\b(unico|una sola vez|una vez|pago unico)\b`, "unico"}, {`\banual\w*|\bal ano\b|\bpor ano\b|\bcada ano\b`, "anual"}, {`\bmensual\w*|\bal mes\b|\bpor mes\b|\bcada mes\b`, "mensual"}} {
		if regexp.MustCompile(x[0]).MatchString(p.msg) {
			return x[1]
		}
	}
	return ""
}

func (p *pedido) metodo() string {
	for _, x := range [][2]string{{"efectivo|cash", "efectivo"}, {"transfer|deposit", "transferencia"}, {"tarjeta", "tarjeta"}, {"paypal", "paypal"}} {
		if regexp.MustCompile(x[0]).MatchString(p.msg) {
			return x[1]
		}
	}
	return ""
}

func (p *pedido) dia(valor string) (int, bool) {
	ns := numeros(normalizeMsg(valor))
	if len(ns) == 0 {
		ns = numeros(diaDePago(p.msg))
	}
	if len(ns) == 0 || !contieneNumero(p.msg, ns[0]) || ns[0] != float64(int(ns[0])) {
		return 0, false
	}
	return int(ns[0]), ns[0] >= 1 && ns[0] <= 28
}

func (p *pedido) mes() int {
	for i, m := range mesesRD {
		if regexp.MustCompile(`\b` + m + `\b`).MatchString(p.msg) {
			return i + 1
		}
	}
	return 0
}

// fecha entiende el día y la hora juntando lo que dijo antes con lo que corrige ahora.
func (p *pedido) fecha() (time.Time, bool) {
	ahora, n := time.Now().In(zonaRD), p.nuevoMsg()
	if p.antes == "" {
		return fechaDicha(n, ahora)
	}
	if t, ok := fechaDicha(horaRe.ReplaceAllString(n, " "), ahora); ok {
		if !horaRe.MatchString(n) && horaRe.MatchString(p.antes) {
			return conHora(p.antes, t), true
		}
		return fechaDicha(n, ahora)
	}
	if horaRe.MatchString(n) {
		if t, ok := fechaDicha(p.antes, ahora); ok {
			return conHora(n, t), true
		}
		return fechaDicha(n, ahora)
	}
	return fechaDicha(p.antes, ahora)
}

// fechaPasada es para los pagos: «ayer», «el 5 de diciembre», «el día 15», «15/12».
func fechaPasada(msg string, ahora time.Time) (time.Time, bool) {
	hoy := time.Date(ahora.Year(), ahora.Month(), ahora.Day(), 12, 0, 0, 0, ahora.Location())
	arma := func(a, m, d int) (time.Time, bool) {
		sin := a == 0
		if sin {
			a = hoy.Year()
		}
		t := time.Date(a, time.Month(m), d, 12, 0, 0, 0, hoy.Location())
		if m < 1 || m > 12 || t.Day() != d {
			return t, false
		}
		if sin && t.After(hoy) {
			t = t.AddDate(-1, 0, 0)
		}
		return t, !t.After(hoy)
	}
	switch {
	case regexp.MustCompile(`\b(antier|anteayer|antes de ayer)\b`).MatchString(msg):
		return hoy.AddDate(0, 0, -2), true
	case regexp.MustCompile(`\bayer\b`).MatchString(msg):
		return hoy.AddDate(0, 0, -1), true
	case regexp.MustCompile(`\bhoy\b`).MatchString(msg):
		return hoy, true
	}
	if m := fechaMes.FindStringSubmatch(msg); m != nil {
		a, _ := strconv.Atoi(m[3])
		d, _ := strconv.Atoi(m[1])
		for i, n := range mesesRD {
			if n == m[2] {
				return arma(a, i+1, d)
			}
		}
	}
	if m := fechaNum.FindStringSubmatch(msg); m != nil {
		a, _ := strconv.Atoi(m[3])
		me, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[1])
		return arma(a, me, d)
	}
	if m := regexp.MustCompile(`\b(?:el|dia|del) (\d{1,2})\b`).FindStringSubmatch(msg); m != nil {
		d, _ := strconv.Atoi(m[1])
		for i := 0; i < 3; i++ {
			t := time.Date(hoy.Year(), hoy.Month()-time.Month(i), d, 12, 0, 0, 0, hoy.Location())
			if t.Day() == d && !t.After(hoy) {
				return t, true
			}
		}
	}
	return hoy, false
}

// ── Cambiar ─────────────────────────────────────────────────────────────────

var puedo = map[string]string{
	"cliente":  "nombre, empresa, teléfono, correo, notas, cuota, moneda, ciclo, día de pago, etapa, colaborador o comisión",
	"cobro":    "monto, moneda, ciclo, día, forma de pago, concepto o notas",
	"pago":     "monto, moneda, fecha, forma de pago o notas",
	"tarea":    "fecha, hora, título, cliente o notas",
	"servicio": "nombre, dirección, costo, cliente, WhatsApp, tipo o para qué sirve",
	"servidor": "nombre, costo, proveedor o cliente",
}

func cambia(p *pedido) string {
	switch p.Cosa {
	case "cobro":
		return cambiaCobro(p)
	case "pago":
		return cambiaPago(p)
	case "tarea":
		return cambiaTarea(p)
	case "servicio":
		return cambiaServicio(p)
	case "servidor":
		return cambiaServidor(p)
	}
	p.Cosa = "cliente"
	return cambiaCliente(p)
}

// noVale pregunta otra vez por un dato que no quedó claro.
func (p *pedido) noVale(campo, que, de string) string {
	l := []cambio{}
	for _, c := range p.Cambios {
		if c.Campo != campo {
			l = append(l, c)
		}
	}
	p.Cambios = l
	return p.falta("campo:"+campo, "¿Cuál es "+que+" de "+de+"?")
}

func (p *pedido) sinCambios(de string) string {
	return p.falta("cambio", "¿Qué le cambio a "+de+"? Puede ser "+puedo[p.Cosa]+".")
}

func extraServicios(db *gorm.DB, id string) float64 {
	var a, b float64
	db.Model(&models.Service{}).Where("client_id = ?", id).Select("COALESCE(SUM(CASE WHEN billing_cycle = 'annual' AND COALESCE(annual_cost,0) > 0 THEN annual_cost/12.0 ELSE COALESCE(monthly_cost,0) END),0)").Scan(&a)
	db.Model(&models.VPS{}).Where("client_id = ?", id).Select("COALESCE(SUM(monthly_cost),0)").Scan(&b)
	return a + b
}

func cuotaDe(c models.Client) (float64, bool) {
	if serviceslayer.ClientBillingCycle(c) == serviceslayer.BillingCycleAnnual {
		if c.AnnualFee > 0 {
			return c.AnnualFee, true
		}
		return c.MonthlyFee * 12, true
	}
	return c.MonthlyFee, false
}

// cobroPrincipal es el cobro que repite la cuota del cliente; se mantienen iguales.
func cobroPrincipal(db *gorm.DB, c models.Client) *models.ClientCharge {
	var chs []models.ClientCharge
	db.Where("client_id = ? AND activo = true AND ciclo IN ('mensual','anual')", c.ID).Find(&chs)
	v, anual := cuotaDe(c)
	if len(chs) != 1 || chs[0].Monto != v || (chs[0].Ciclo == "anual") != anual {
		return nil
	}
	return &chs[0]
}

func cambiaCliente(p *pedido) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	// Lo que se reconoce solo, aunque la IA no lo haya puesto en la ficha
	if v := telefonoDicho(p.mensaje); v != "" {
		p.Cambios = ponCambio(p.Cambios, cambio{"telefono", v})
	}
	if v := correoRe.FindString(p.mensaje); v != "" {
		p.Cambios = ponCambio(p.Cambios, cambio{"correo", v})
	}
	set, l := map[string]interface{}{}, []string{}
	nueva := c
	for _, x := range p.Cambios {
		switch x.Campo {
		case "nombre":
			v := p.palabra(x.Valor)
			if v == "" || pelado(v) == pelado(c.Name) {
				return p.noVale("nombre", "el nombre nuevo", c.Name)
			}
			set["name"], l = v, append(l, linea("Nombre", c.Name, v))
		case "empresa":
			v := p.palabra(x.Valor)
			if v == "" {
				return p.noVale("empresa", "la empresa", c.Name)
			}
			set["company_name"], l = v, append(l, linea("Empresa", derefStr(c.CompanyName), v))
		case "telefono":
			v := telefonoDicho(p.mensaje)
			if v == "" {
				if quitaRe.MatchString(p.nuevoMsg()) {
					set["phone"], l = nil, append(l, linea("Teléfono", derefStr(c.Phone), "ninguno"))
					continue
				}
				return p.noVale("telefono", "el teléfono completo", c.Name)
			}
			set["phone"], l = v, append(l, linea("Teléfono", derefStr(c.Phone), v))
		case "correo":
			v := correoRe.FindString(p.mensaje)
			if v == "" {
				if quitaRe.MatchString(p.nuevoMsg()) {
					set["email"], l = nil, append(l, linea("Correo", derefStr(c.Email), "ninguno"))
					continue
				}
				return p.noVale("correo", "el correo", c.Name)
			}
			set["email"], l = v, append(l, linea("Correo", derefStr(c.Email), v))
		case "notas":
			v := p.palabra(x.Valor)
			if v == "" {
				return p.noVale("notas", "la nota", c.Name)
			}
			set["notes"], l = v, append(l, linea("Notas", cortaRunas(derefStr(c.Notes), 80), v))
		case "dia_pago":
			d, ok := p.dia(x.Valor)
			if !ok {
				if d > 28 {
					p.Cambios = nil
					return p.falta("campo:dia_pago", "El día de pago tiene que ser del 1 al 28. ¿Qué día le pongo?", "28", "15", "1")
				}
				return p.noVale("dia_pago", "el día de pago", c.Name)
			}
			set["payment_day"], nueva.PaymentDay = d, d
			l = append(l, linea("Día de pago", strconv.Itoa(c.PaymentDay), strconv.Itoa(d)))
		case "mes":
			if m := p.mes(); m > 0 {
				set["payment_month"], nueva.PaymentMonth = m, m
				l = append(l, linea("Mes de pago", mesesRD[(max(c.PaymentMonth, 1)-1)%12], mesesRD[m-1]))
			}
		case "etapa":
			v := ""
			for _, e := range []string{"levantamiento", "cotizacion", "implementacion", "activo", "suspendido"} {
				if strings.Contains(p.msg, strings.TrimSuffix(e, "o")) {
					v = e
				}
			}
			if v == "" {
				return p.falta("campo:etapa", "¿En qué etapa pongo a "+c.Name+"?", "Levantamiento", "Cotización", "Implementación", "Activo", "Suspendido")
			}
			set["stage"], l = v, append(l, linea("Etapa", c.Stage, v))
		case "colaborador":
			var us []models.User
			p.te.db.Where("role IN ('affiliate','collaborator','admin') AND is_active = true").Find(&us)
			antes := ""
			for _, u := range us {
				if c.AffiliateID != nil && u.ID == *c.AffiliateID {
					antes = u.Name
				}
			}
			v := p.palabra(x.Valor)
			u, q := cual(p, us, v, "colaborador", "campo:colaborador", func(u models.User) string { return u.Name })
			if q != "" {
				if quitaRe.MatchString(p.nuevoMsg()) {
					p.sigue = Hilo{}
					set["affiliate_id"], l = nil, append(l, linea("Colaborador", antes, "ninguno"))
					continue
				}
				return q
			}
			set["affiliate_id"], l = u.ID, append(l, linea("Colaborador", antes, u.Name))
		case "comision":
			v, ok := p.numero(x.Valor, c.MonthlyFeeCollaborator)
			if !ok {
				return p.noVale("comision", "la comisión del colaborador", c.Name)
			}
			set["monthly_fee_collaborator"], nueva.MonthlyFeeCollaborator = v, v
			l = append(l, linea("Comisión al mes", plata(c.MonthlyFeeCollaborator, c.Currency), plata(v, c.Currency)))
		case "ciclo":
			// se mira abajo, junto con la cuota
		case "cuota", "monto", "costo", "moneda":
		default:
			return "Eso no lo puedo cambiar de un cliente. Puedo cambiar " + puedo["cliente"] + "."
		}
	}
	// Dinero: ciclo, moneda y cuota van juntos
	tiene := func(ks ...string) (string, bool) {
		for _, x := range p.Cambios {
			for _, k := range ks {
				if x.Campo == k {
					return x.Valor, true
				}
			}
		}
		return "", false
	}
	vieja, eraAnual := cuotaDe(c)
	esAnual := eraAnual
	if _, ok := tiene("ciclo"); ok {
		switch p.ciclo() {
		case "anual":
			esAnual = true
		case "mensual":
			esAnual = false
		default:
			return p.falta("campo:ciclo", "¿"+c.Name+" paga mensual o anual? Lo de cada 3 o 6 meses va como un cobro aparte.", "Mensual", "Anual")
		}
	}
	valor, hayCuota := tiene("cuota", "monto", "costo")
	if esAnual != eraAnual && !hayCuota {
		return p.falta("campo:cuota", map[bool]string{true: "¿De cuánto será la cuota anual de ", false: "¿De cuánto será la cuota mensual de "}[esAnual]+c.Name+"?")
	}
	cur := c.Currency
	if cur == "" {
		cur = "USD"
	}
	curNueva := cur
	if v := p.monedaDicha(); v != "" {
		if _, pide := tiene("moneda"); pide || hayCuota {
			curNueva = v
		}
	}
	if hayCuota || curNueva != cur || esAnual != eraAnual {
		v := vieja
		if hayCuota {
			var ok bool
			if v, ok = p.numero(valor, vieja); !ok {
				return p.noVale("cuota", "la cuota nueva", c.Name)
			}
		}
		nueva.Currency = curNueva
		if esAnual {
			nueva.BillingCycle, nueva.AnnualFee, nueva.MonthlyFee = serviceslayer.BillingCycleAnnual, v, 0
			nueva.PaymentMonth = max(nueva.PaymentMonth, 1)
		} else {
			nueva.BillingCycle, nueva.MonthlyFee, nueva.AnnualFee = serviceslayer.BillingCycleMonthly, v, 0
		}
		set["currency"], set["billing_cycle"], set["monthly_fee"], set["annual_fee"], set["payment_month"] = curNueva, nueva.BillingCycle, nueva.MonthlyFee, nueva.AnnualFee, nueva.PaymentMonth
		t := map[bool]string{true: " al año", false: " al mes"}
		l = append(l, linea("Cuota", plata(vieja, cur)+t[eraAnual], plata(v, curNueva)+t[esAnual]))
		if e := extraServicios(p.te.db, c.ID); e > 0 && !esAnual {
			l = append(l, fmt.Sprintf("Se le suman %.2f al mes de sus servicios: en total %s.", e, plata(v+e, curNueva)))
		}
	}
	if len(set) == 0 {
		return p.sinCambios(c.Name)
	}
	// El cobro que repite la cuota se mueve con ella
	ch := cobroPrincipal(p.te.db, c)
	nombre := c.Name
	if v, ok := set["name"].(string); ok {
		nombre = v
	}
	visto := c.UpdatedAt
	if set["currency"] != nil || set["monthly_fee_collaborator"] != nil {
		set["monthly_fee_company"] = max(nueva.MonthlyFee-nueva.MonthlyFeeCollaborator, 0)
	}
	l = append(l, p.sinUsar(c.Name+" "+strings.Join(l, " "))...)
	return p.confirma("¿Guardo estos cambios de "+c.Name+"?", l, "Datos de "+nombre+" guardados.", "UPDATE", "client", func(tx *gorm.DB) error {
		if err := igual(tx.Model(&models.Client{}).Where("id = ? AND updated_at = ?", c.ID, visto).Updates(set)); err != nil {
			return err
		}
		if ch == nil {
			return nil
		}
		v, anual := cuotaDe(nueva)
		s := map[string]interface{}{"monto": v, "ciclo": map[bool]string{true: "anual", false: "mensual"}[anual],
			"moneda": orDefecto(nueva.Currency, ch.Moneda), "monto_colaborador": nueva.MonthlyFeeCollaborator, "monto_renace": max(v-nueva.MonthlyFeeCollaborator, 0)}
		if nueva.PaymentDay >= 1 && nueva.PaymentDay <= 28 {
			s["dia_cobro"] = nueva.PaymentDay
		}
		if anual {
			s["meses"] = strconv.Itoa(max(nueva.PaymentMonth, 1))
		}
		return igual(tx.Model(&models.ClientCharge{}).Where("id = ?", ch.ID).Updates(s))
	}, c.ID)
}

func orDefecto(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func pausaCliente(p *pedido) string    { return p.activa(false) }
func reactivaCliente(p *pedido) string { return p.activa(true) }

func (p *pedido) activa(si bool) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	if c.IsActive == si {
		return c.Name + map[bool]string{true: " ya está activo.", false: " ya está desactivado."}[si]
	}
	q, d, listo := "¿Desactivo a "+c.Name+"?", "Deja de salir en cobros, atrasos y avisos. Sus datos y pagos se quedan, y se puede reactivar.", c.Name+" quedó desactivado."
	if si {
		q, d, listo = "¿Reactivo a "+c.Name+"?", "Vuelve a salir en cobros y atrasos, con cuota de "+dinero(c, serviceslayer.ClientChargeAmount(c))+".", c.Name+" está activo otra vez."
	}
	return p.confirma(q, []string{d}, listo, "UPDATE", "client", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.Client{}).Where("id = ?", c.ID).Update("is_active", si))
	})
}

// ── Cobros (planes de pago de un cliente) ───────────────────────────────────

func nombreCobro(c models.ClientCharge) string {
	t := fmt.Sprintf("%s, %s %s, día %d", c.Concepto, plata(c.Monto, c.Moneda), c.Ciclo, c.DiaCobro)
	if !c.Activo {
		t += " (apagado)"
	}
	return t
}

func (p *pedido) cobro() (models.Client, models.ClientCharge, string) {
	var nada models.ClientCharge
	c, pregunta := p.cliente()
	if pregunta != "" {
		return c, nada, pregunta
	}
	var chs []models.ClientCharge
	p.te.db.Where("client_id = ?", c.ID).Order("activo desc, created_at asc").Find(&chs)
	if len(chs) == 0 {
		return c, nada, c.Name + " no tiene cobros anotados."
	}
	if len(chs) == 1 {
		return c, chs[0], ""
	}
	if p.Otro != "" {
		for _, x := range chs {
			if pelado(nombreCobro(x)) == pelado(p.Otro) {
				return c, x, ""
			}
		}
	}
	// Por el ciclo o el concepto que dijo, si señala a uno solo
	var r []models.ClientCharge
	for _, x := range chs {
		if strings.Contains(p.antesYnuevo(), pelado(x.Concepto)) {
			r = append(r, x)
		}
	}
	if len(r) == 0 && p.Cosa == "cobro" {
		for _, x := range chs {
			if p.ciclo() == x.Ciclo && x.Activo {
				r = append(r, x)
			}
		}
	}
	if len(r) == 1 {
		return c, r[0], ""
	}
	var l []string
	for _, x := range chs {
		l = append(l, nombreCobro(x))
	}
	return c, nada, p.falta("otro", c.Name+" tiene varios cobros. ¿Cuál?", l...)
}

func cambiaCobro(p *pedido) string {
	c, ch, pregunta := p.cobro()
	if pregunta != "" {
		return pregunta
	}
	n, l := ch, []string{}
	for _, x := range p.Cambios {
		switch x.Campo {
		case "monto", "cuota", "costo":
			v, ok := p.numero(x.Valor, ch.Monto)
			if !ok || v <= 0 {
				return p.noVale(x.Campo, "el monto nuevo del cobro", c.Name)
			}
			n.Monto = v
			if m := p.monedaDicha(); m != "" {
				n.Moneda = m
			}
		case "moneda":
			if n.Moneda = p.monedaDicha(); n.Moneda == "" {
				return p.falta("campo:moneda", "¿En qué moneda?", "Pesos", "Dólares")
			}
		case "ciclo":
			if n.Ciclo = p.ciclo(); n.Ciclo == "" {
				return p.falta("campo:ciclo", "¿Cada cuánto se cobra?", "Mensual", "Trimestral", "Semestral", "Anual", "Una sola vez")
			}
		case "dia_pago", "fecha":
			d, ok := p.dia(x.Valor)
			if !ok {
				return p.falta("campo:dia_pago", "¿Qué día se cobra? Tiene que ser del 1 al 28.", "28", "15", "1")
			}
			n.DiaCobro = d
		case "metodo":
			if n.MetodoPago = p.metodo(); n.MetodoPago == "" {
				return p.falta("campo:metodo", "¿Cómo paga?", "Transferencia", "Efectivo", "Tarjeta", "PayPal")
			}
		case "concepto", "nombre":
			v := p.palabra(x.Valor)
			if v == "" {
				return p.noVale(x.Campo, "el concepto nuevo del cobro", c.Name)
			}
			n.Concepto = v
		case "notas":
			v := p.palabra(x.Valor)
			if v == "" {
				return p.noVale("notas", "la nota del cobro", c.Name)
			}
			n.Notas = &v
		case "estado":
			n.Activo = !regexp.MustCompile(`\b(apaga\w*|desactiva\w*|pausa\w*|quita\w*|inactiv\w*)\b`).MatchString(p.msg)
		default:
			return "Eso no lo puedo cambiar de un cobro. Puedo cambiar " + puedo["cobro"] + "."
		}
	}
	if n.Monto != ch.Monto || n.Moneda != ch.Moneda {
		l = append(l, linea("Monto", plata(ch.Monto, ch.Moneda), plata(n.Monto, n.Moneda)))
	}
	if n.Ciclo != ch.Ciclo {
		l = append(l, linea("Ciclo", ch.Ciclo, n.Ciclo))
	}
	if n.DiaCobro != ch.DiaCobro {
		l = append(l, linea("Día", strconv.Itoa(ch.DiaCobro), strconv.Itoa(n.DiaCobro)))
	}
	if n.MetodoPago != ch.MetodoPago {
		l = append(l, linea("Forma de pago", ch.MetodoPago, n.MetodoPago))
	}
	if n.Concepto != ch.Concepto {
		l = append(l, linea("Concepto", ch.Concepto, n.Concepto))
	}
	if derefStr(n.Notas) != derefStr(ch.Notas) {
		l = append(l, linea("Notas", derefStr(ch.Notas), derefStr(n.Notas)))
	}
	if n.Activo != ch.Activo {
		l = append(l, linea("Estado", map[bool]string{true: "encendido", false: "apagado"}[ch.Activo], map[bool]string{true: "encendido", false: "apagado"}[n.Activo]))
	}
	if len(l) == 0 {
		return p.sinCambios("ese cobro de " + c.Name)
	}
	n.MontoRenace = max(n.Monto-n.MontoColaborador, 0)
	// Si ese cobro es la cuota del cliente, la cuota se mueve con él
	var set map[string]interface{}
	if pr := cobroPrincipal(p.te.db, c); pr != nil && pr.ID == ch.ID && n.Activo && (n.Ciclo == "mensual" || n.Ciclo == "anual") {
		set = map[string]interface{}{"currency": n.Moneda, "payment_day": n.DiaCobro, "billing_cycle": serviceslayer.BillingCycleMonthly, "monthly_fee": n.Monto, "annual_fee": 0}
		if n.Ciclo == "anual" {
			set["billing_cycle"], set["monthly_fee"], set["annual_fee"] = serviceslayer.BillingCycleAnnual, 0, n.Monto
		}
		l = append(l, "Es su cuota principal, así que también cambia en los atrasos.")
	}
	visto := ch.UpdatedAt
	return p.confirma("¿Guardo estos cambios en el cobro «"+ch.Concepto+"» de "+c.Name+"?", l, "Cobro de "+c.Name+" guardado.", "UPDATE", "client_charge", func(tx *gorm.DB) error {
		if err := igual(tx.Model(&models.ClientCharge{}).Where("id = ? AND updated_at = ?", ch.ID, visto).Updates(map[string]interface{}{
			"monto": n.Monto, "moneda": n.Moneda, "ciclo": n.Ciclo, "dia_cobro": n.DiaCobro, "metodo_pago": n.MetodoPago,
			"concepto": n.Concepto, "notas": n.Notas, "activo": n.Activo, "monto_renace": n.MontoRenace})); err != nil || set == nil {
			return err
		}
		return igual(tx.Model(&models.Client{}).Where("id = ?", c.ID).Updates(set))
	}, c.ID)
}

func haceCobro(p *pedido) string {
	c, pregunta := p.cliente()
	if pregunta != "" {
		return pregunta
	}
	m := p.montoDicho()
	if m <= 0 {
		return p.falta("monto", "¿De cuánto es el cobro nuevo de "+c.Name+"?")
	}
	concepto := strings.TrimSpace(p.Texto)
	if concepto == "" {
		return p.falta("texto", "¿Por qué concepto se lo cobro a "+c.Name+"?")
	}
	r := []rune(concepto)
	ch := models.ClientCharge{ClientID: c.ID, Concepto: strings.ToUpper(string(r[:1])) + string(r[1:]), Monto: m, MontoRenace: m, Moneda: p.moneda(orDefecto(c.Currency, "USD")),
		Ciclo: orDefecto(p.ciclo(), "mensual"), DiaCobro: min(max(c.PaymentDay, 1), 28), MetodoPago: orDefecto(p.metodo(), "transferencia"), Activo: true}
	if d, ok := p.dia(""); ok {
		ch.DiaCobro = d
	}
	return p.confirma("¿Le agrego este cobro a "+c.Name+"?", []string{"• " + nombreCobro(ch), "Queda en su lista de cobros. Los avisos de atraso siguen mirando su cuota principal."},
		"Cobro agregado a "+c.Name+".", "CREATE", "client_charge", func(tx *gorm.DB) error {
			n := ch
			return tx.Create(&n).Error
		})
}

// ── Pagos ya anotados ───────────────────────────────────────────────────────

func nombrePago(x models.Payment) string {
	return fmt.Sprintf("%s del %s", plata(x.Amount, x.Currency), x.Date.In(zonaRD).Format("02/01/2006"))
}

func (p *pedido) pago() (models.Client, models.Payment, string) {
	var nada models.Payment
	c, pregunta := p.cliente()
	if pregunta != "" {
		return c, nada, pregunta
	}
	var ps []models.Payment
	p.te.db.Where("client_id = ?", c.ID).Order("date desc, created_at desc").Limit(6).Find(&ps)
	if len(ps) == 0 {
		return c, nada, c.Name + " no tiene pagos anotados."
	}
	if len(ps) == 1 || strings.Contains(p.msg, "ultimo") {
		return c, ps[0], ""
	}
	if p.Otro != "" {
		for _, x := range ps {
			if pelado(nombrePago(x)) == pelado(p.Otro) {
				return c, x, ""
			}
		}
	}
	var r []models.Payment
	for _, x := range ps {
		if contieneNumero(p.msg, x.Amount) {
			r = append(r, x)
		}
	}
	if len(r) == 1 {
		return c, r[0], ""
	}
	var l []string
	for _, x := range ps {
		l = append(l, nombrePago(x))
	}
	return c, nada, p.falta("otro", c.Name+" tiene varios pagos. ¿Cuál?", l...)
}

func cambiaPago(p *pedido) string {
	c, x, pregunta := p.pago()
	if pregunta != "" {
		return pregunta
	}
	set, l := map[string]interface{}{}, []string{}
	for _, k := range p.Cambios {
		switch k.Campo {
		case "monto", "cuota", "costo":
			v, ok := p.numero(k.Valor, x.Amount)
			if !ok || v <= 0 {
				return p.noVale(k.Campo, "el monto correcto del pago", c.Name)
			}
			cur := orDefecto(p.monedaDicha(), x.Currency)
			set["amount"], set["currency"] = v, cur
			l = append(l, linea("Monto", plata(x.Amount, x.Currency), plata(v, cur)))
		case "moneda":
			v := p.monedaDicha()
			if v == "" {
				return p.falta("campo:moneda", "¿En qué moneda fue?", "Pesos", "Dólares")
			}
			if set["currency"] == nil {
				set["currency"], l = v, append(l, linea("Monto", plata(x.Amount, x.Currency), plata(x.Amount, v)))
			}
		case "fecha", "dia_pago":
			f, ok := fechaPasada(p.msg, time.Now().In(zonaRD))
			if !ok {
				return p.noVale("fecha", "la fecha correcta del pago", c.Name)
			}
			set["date"], l = f, append(l, linea("Fecha", x.Date.In(zonaRD).Format("02/01/2006"), f.Format("02/01/2006")))
		case "metodo":
			v := p.metodo()
			if v == "" {
				return p.falta("campo:metodo", "¿Cómo pagó?", "Transferencia", "Efectivo", "Tarjeta", "PayPal")
			}
			set["payment_method"], l = v, append(l, linea("Forma de pago", x.PaymentMethod, v))
		case "notas":
			v := p.palabra(k.Valor)
			if v == "" {
				return p.noVale("notas", "la nota del pago", c.Name)
			}
			set["notes"], l = v, append(l, linea("Notas", derefStr(x.Notes), v))
		default:
			return "Eso no lo puedo cambiar de un pago. Puedo cambiar " + puedo["pago"] + "."
		}
	}
	if len(set) == 0 {
		return p.sinCambios("ese pago de " + c.Name)
	}
	return p.confirma("¿Corrijo el pago de "+c.Name+" de "+nombrePago(x)+"?", l, "Pago de "+c.Name+" corregido.", "UPDATE", "payment", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.Payment{}).Where("id = ? AND amount = ?", x.ID, x.Amount).Updates(set))
	})
}

// ── Tareas ──────────────────────────────────────────────────────────────────

func (p *pedido) tarea() (models.ScheduledTask, string) {
	var ts []models.ScheduledTask
	p.te.db.Preload("Client").Where("status = 'pending'").Order("scheduled_at asc").Find(&ts)
	var nada models.ScheduledTask
	if len(ts) == 0 {
		return nada, "No hay tareas pendientes."
	}
	titulo := func(t models.ScheduledTask) string { return t.Title }
	q := p.Nombre
	if q == "" {
		q = sinFecha(p.Texto)
	}
	if q == "" && len(ts) == 1 {
		return ts[0], ""
	}
	if r := parecidos(ts, q, titulo); len(r) == 0 && p.Texto != "" && q != p.Texto {
		q = sinFecha(p.Texto)
	}
	return cual(p, ts, q, "tarea", "nombre", titulo)
}

func cuandoEs(t time.Time) string { return t.In(zonaRD).Format("02/01/2006 a las 3:04 PM") }

func cambiaTarea(p *pedido) string {
	t, pregunta := p.tarea()
	if pregunta != "" {
		return pregunta
	}
	set, l := map[string]interface{}{}, []string{}
	for _, k := range p.Cambios {
		switch k.Campo {
		case "fecha", "dia_pago":
			f, ok := p.fecha()
			vieja := t.ScheduledAt.In(zonaRD)
			if horaRe.MatchString(p.msg) && !diaDicho(p.msg) {
				f, ok = conHora(p.msg, vieja), true // solo cambió la hora
			} else if ok && !horaRe.MatchString(p.msg) && enTantosCorto.FindString(p.msg) == "" {
				f = time.Date(f.Year(), f.Month(), f.Day(), vieja.Hour(), vieja.Minute(), 0, 0, zonaRD) // solo el día
			}
			if !ok || f.Before(time.Now()) {
				return p.falta("campo:fecha", "¿Para cuándo paso «"+t.Title+"»?", "Mañana", "El lunes", "En 7 días")
			}
			set["scheduled_at"], l = f, append(l, linea("Fecha", cuandoEs(t.ScheduledAt), cuandoEs(f)))
		case "nombre", "concepto":
			v := p.palabra(k.Valor)
			if v == "" {
				return p.noVale(k.Campo, "el título nuevo", t.Title)
			}
			set["title"], l = v, append(l, linea("Título", t.Title, v))
		case "notas":
			v := p.palabra(k.Valor)
			if v == "" {
				return p.noVale("notas", "la nota", t.Title)
			}
			set["description"], l = v, append(l, linea("Notas", derefStr(t.Description), v))
		case "cliente":
			c, q := cual(p, activos(p.te.db, ""), p.palabra(k.Valor), "cliente", "campo:cliente", nombreCliente)
			if q != "" {
				return q
			}
			set["client_id"], l = c.ID, append(l, linea("Cliente", ptrStr(t.Client), c.Name))
		default:
			return "Eso no lo puedo cambiar de una tarea. Puedo cambiar " + puedo["tarea"] + "."
		}
	}
	if len(set) == 0 {
		return p.sinCambios("«" + t.Title + "»")
	}
	return p.confirma("¿Cambio la tarea «"+t.Title+"»?", l, "Tarea guardada.", "UPDATE", "scheduled_task", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.ScheduledTask{}).Where("id = ? AND status = 'pending'", t.ID).Updates(set))
	})
}

var enTantosCorto = regexp.MustCompile(`\b(?:en|dentro de) \d{1,3} (?:minuto|hora)s?\b`)

func diaDicho(msg string) bool {
	_, ok := fechaDicha(horaRe.ReplaceAllString(msg, " "), time.Now().In(zonaRD))
	return ok
}

// ── Servicios y servidores ──────────────────────────────────────────────────

func (p *pedido) dueno(valor, id string, antes *models.Client) (interface{}, string, string) {
	if quitaRe.MatchString(p.nuevoMsg()) {
		return nil, linea("Cliente", nombreOnada(antes), "ninguno"), ""
	}
	c, q := cual(p, activos(p.te.db, ""), p.palabra(valor), "cliente", "campo:cliente", nombreCliente)
	if q != "" {
		return nil, "", q
	}
	return c.ID, linea("Cliente", nombreOnada(antes), c.Name), ""
}

func nombreOnada(c *models.Client) string {
	if c == nil {
		return ""
	}
	return c.Name
}

func nombreCliente(c models.Client) string { return c.Name }

func cambiaServicio(p *pedido) string {
	s, pregunta := p.servicio(p.Nombre, "nombre")
	if pregunta != "" {
		return pregunta
	}
	set, l := map[string]interface{}{}, []string{}
	tocados := []string{derefStr(s.ClientID)}
	for _, k := range p.Cambios {
		switch k.Campo {
		case "nombre", "concepto":
			v := p.palabra(k.Valor)
			if v == "" {
				return p.noVale(k.Campo, "el nombre nuevo", s.Name)
			}
			set["name"], l = v, append(l, linea("Nombre", s.Name, v))
		case "direccion":
			m := dominioRe.FindString(p.nuevo)
			if m == "" {
				if m = dominioRe.FindString(p.mensaje); m == "" {
					return p.noVale("direccion", "la dirección web", s.Name)
				}
			}
			v := serviceslayer.NormalizeURL(m)
			set["url"], l = v, append(l, linea("Dirección", derefStr(s.URL), v))
		case "costo", "cuota", "monto":
			anual := s.BillingCycle == serviceslayer.BillingCycleAnnual
			viejo := s.MonthlyCost
			if anual {
				viejo = s.AnnualCost
			}
			if c := p.ciclo(); c == "anual" || c == "mensual" {
				anual = c == "anual"
			}
			v, ok := p.numero(k.Valor, viejo)
			if !ok {
				return p.noVale(k.Campo, "el costo nuevo", s.Name)
			}
			set["monthly_cost"], set["annual_cost"], set["billing_cycle"] = v, 0, serviceslayer.BillingCycleMonthly
			t := " al mes"
			if anual {
				set["monthly_cost"], set["annual_cost"], set["billing_cycle"], t = 0, v, serviceslayer.BillingCycleAnnual, " al año"
			}
			l = append(l, linea("Costo", fmt.Sprintf("%.2f", viejo), fmt.Sprintf("%.2f%s", v, t)))
			if s.Client != nil {
				l = append(l, "Se suma a lo que paga "+s.Client.Name+".")
			}
		case "cliente":
			id, t, q := p.dueno(k.Valor, "", s.Client)
			if q != "" {
				return q
			}
			set["client_id"], l = id, append(l, t)
			if v, ok := id.(string); ok {
				tocados = append(tocados, v)
			}
		case "telefono":
			v := telefonoDicho(p.mensaje)
			if v == "" {
				return p.noVale("telefono", "el WhatsApp completo", s.Name)
			}
			set["whats_app_phone"], l = v, append(l, linea("WhatsApp", derefStr(s.WhatsAppPhone), v))
		case "tipo":
			v := strings.ToLower(p.palabra(k.Valor))
			if v == "" {
				return p.noVale("tipo", "el tipo", s.Name)
			}
			set["type"], l = v, append(l, linea("Tipo", s.Type, v))
		case "notas":
			v := p.palabra(k.Valor)
			if v == "" {
				return p.noVale("notas", "el uso", s.Name)
			}
			set["purpose"], l = v, append(l, linea("Para qué sirve", derefStr(s.Purpose), v))
		default:
			return "Eso no lo puedo cambiar de un servicio. Puedo cambiar " + puedo["servicio"] + "."
		}
	}
	if len(set) == 0 {
		return p.sinCambios(s.Name)
	}
	l = append(l, p.sinUsar(s.Name+" "+strings.Join(l, " "))...)
	return p.confirma("¿Guardo estos cambios del servicio "+s.Name+"?", l, "Servicio "+s.Name+" guardado.", "UPDATE", "service", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.Service{}).Where("id = ?", s.ID).Updates(set))
	}, tocados...)
}

func haceServicio(p *pedido) string {
	if p.Nombre == "" {
		return p.falta("nombre", "¿Cómo se llama el servicio nuevo?")
	}
	s := models.Service{Name: p.Nombre, Type: "web", Status: "unknown", MonthlyCost: p.montoDicho()}
	if strings.Contains(p.msg, "odoo") {
		s.Type = "odoo"
	}
	l := []string{"• Nombre: " + s.Name}
	if m := dominioRe.FindString(p.mensaje); m != "" {
		v := serviceslayer.NormalizeURL(m)
		s.URL, l = &v, append(l, "• Dirección: "+v)
	}
	if p.Otro != "" {
		c, q := cual(p, activos(p.te.db, ""), p.Otro, "cliente", "otro", nombreCliente)
		if q != "" {
			return q
		}
		s.ClientID, l = &c.ID, append(l, "• Cliente: "+c.Name)
	}
	if s.MonthlyCost > 0 {
		l = append(l, fmt.Sprintf("• Costo: %.2f al mes", s.MonthlyCost))
	}
	l = append(l, "Solo lo anoto en RNV Manager; no instala nada en un servidor.")
	return p.confirma("¿Agrego el servicio "+s.Name+"?", l, "Servicio "+s.Name+" agregado.", "CREATE", "service", func(tx *gorm.DB) error {
		n := s
		return tx.Create(&n).Error
	}, derefStr(s.ClientID))
}

func (p *pedido) servidor() (models.VPS, string) {
	var vs []models.VPS
	p.te.db.Preload("Client").Order("name asc").Find(&vs)
	if p.Nombre == "" && p.paginaVPS != "" {
		for _, v := range vs {
			if v.ID == p.paginaVPS {
				return v, ""
			}
		}
	}
	return cual(p, vs, p.Nombre, "servidor", "nombre", func(v models.VPS) string { return v.Name })
}

func cambiaServidor(p *pedido) string {
	v, pregunta := p.servidor()
	if pregunta != "" {
		return pregunta
	}
	set, l := map[string]interface{}{}, []string{}
	tocados := []string{derefStr(v.ClientID)}
	for _, k := range p.Cambios {
		switch k.Campo {
		case "nombre":
			n := p.palabra(k.Valor)
			if n == "" {
				return p.noVale("nombre", "el nombre nuevo", v.Name)
			}
			set["name"], l = n, append(l, linea("Nombre", v.Name, n))
		case "costo", "cuota", "monto":
			n, ok := p.numero(k.Valor, v.MonthlyCost)
			if !ok {
				return p.noVale(k.Campo, "el costo al mes", v.Name)
			}
			set["monthly_cost"], l = n, append(l, linea("Costo al mes", plata(v.MonthlyCost, "USD"), plata(n, "USD")))
		case "empresa", "tipo", "proveedor":
			n := p.palabra(k.Valor)
			if n == "" {
				return p.noVale(k.Campo, "el proveedor", v.Name)
			}
			set["provider"], l = n, append(l, linea("Proveedor", v.Provider, n))
		case "cliente":
			id, t, q := p.dueno(k.Valor, "", v.Client)
			if q != "" {
				return q
			}
			set["client_id"], l = id, append(l, t)
			if n, ok := id.(string); ok {
				tocados = append(tocados, n)
			}
		default:
			return "Desde aquí puedo cambiar " + puedo["servidor"] + ". La dirección IP y la entrada se cambian en la página Servidores."
		}
	}
	if len(set) == 0 {
		return p.sinCambios(v.Name)
	}
	return p.confirma("¿Guardo estos cambios del servidor "+v.Name+"?", l, "Servidor "+v.Name+" guardado.", "UPDATE", "vps", func(tx *gorm.DB) error {
		return igual(tx.Model(&models.VPS{}).Where("id = ?", v.ID).Updates(set))
	}, tocados...)
}

// ── Borrar ──────────────────────────────────────────────────────────────────

func borra(p *pedido) string {
	switch p.Cosa {
	case "cobro":
		c, ch, q := p.cobro()
		if q != "" {
			return q
		}
		return p.confirma("¿Borro este cobro de "+c.Name+"?", []string{"• " + nombreCobro(ch), "No se puede deshacer."}, "Cobro de "+c.Name+" borrado.", "DELETE", "client_charge", func(tx *gorm.DB) error {
			return igual(tx.Where("id = ?", ch.ID).Delete(&models.ClientCharge{}))
		})
	case "pago":
		c, x, q := p.pago()
		if q != "" {
			return q
		}
		return p.confirma("¿Borro este pago de "+c.Name+"?", []string{"• " + nombrePago(x), "No se puede deshacer. Si era el de este mes, vuelve a salir como pendiente."}, "Pago de "+c.Name+" borrado: "+nombrePago(x)+".", "DELETE", "payment", func(tx *gorm.DB) error {
			return igual(tx.Where("id = ?", x.ID).Delete(&models.Payment{}))
		})
	case "tarea":
		t, q := p.tarea()
		if q != "" {
			return q
		}
		return p.confirma("¿Cancelo la tarea «"+t.Title+"»?", []string{"• " + cuandoEs(t.ScheduledAt)}, "Tarea cancelada: "+t.Title+".", "DELETE", "scheduled_task", func(tx *gorm.DB) error {
			return igual(tx.Model(&models.ScheduledTask{}).Where("id = ? AND status = 'pending'", t.ID).Update("status", "cancelled"))
		})
	case "servicio":
		s, q := p.servicio(p.Nombre, "nombre")
		if q != "" {
			return q
		}
		l := []string{"Se quita de RNV Manager; no apaga nada en el servidor. No se puede deshacer."}
		if s.Client != nil {
			l = append([]string{"• Cliente: " + s.Client.Name}, l...)
		}
		return p.confirma("¿Borro el servicio "+s.Name+"?", l, "Servicio "+s.Name+" borrado.", "DELETE", "service", func(tx *gorm.DB) error {
			if err := tx.Model(&models.ScheduledTask{}).Where("service_id = ?", s.ID).Update("service_id", nil).Error; err != nil {
				return err
			}
			if err := tx.Model(&models.Credential{}).Where("service_id = ?", s.ID).Update("service_id", nil).Error; err != nil {
				return err
			}
			return igual(tx.Where("id = ?", s.ID).Delete(&models.Service{}))
		}, derefStr(s.ClientID))
	case "servidor":
		return "Un servidor no lo borro desde aquí, porque se lleva todos sus servicios. Se hace en la página Servidores."
	case "cliente", "":
		return borraCliente(p)
	}
	return "Eso no lo puedo borrar desde aquí."
}

func borraCliente(p *pedido) string {
	p.Cosa = "cliente"
	c, q := p.cliente()
	if q != "" {
		return q
	}
	var pagos, cobros, servicios, tareas int64
	p.te.db.Model(&models.Payment{}).Where("client_id = ?", c.ID).Count(&pagos)
	p.te.db.Model(&models.ClientCharge{}).Where("client_id = ?", c.ID).Count(&cobros)
	p.te.db.Model(&models.Service{}).Where("client_id = ?", c.ID).Count(&servicios)
	p.te.db.Model(&models.ScheduledTask{}).Where("client_id = ?", c.ID).Count(&tareas)
	if pagos > 0 {
		return c.Name + " tiene " + plural(pagos, "pago anotado", "pagos anotados") + ", así que no se borra para no perder esas cuentas. Lo puedo desactivar: deja de salir en cobros y avisos." + botones("Desactiva a "+c.Name)
	}
	l := []string{"• Se borran sus datos y " + plural(cobros, "cobro", "cobros") + "."}
	if servicios+tareas > 0 {
		l = append(l, "• Sus "+plural(servicios, "servicio", "servicios")+" y "+plural(tareas, "tarea", "tareas")+" se quedan, sin cliente.")
	}
	l = append(l, "No se puede deshacer. Si solo dejó de trabajar con usted, es mejor desactivarlo.")
	return p.confirma("¿Borro al cliente "+c.Name+" para siempre?", l, "Cliente "+c.Name+" borrado.", "DELETE", "client", func(tx *gorm.DB) error {
		var n int64
		if tx.Model(&models.Payment{}).Where("client_id = ?", c.ID).Count(&n); n > 0 {
			return errCambio
		}
		for _, m := range []interface{}{&models.ScheduledTask{}, &models.Service{}, &models.VPS{}, &models.Credential{}} {
			if err := tx.Model(m).Where("client_id = ?", c.ID).Update("client_id", nil).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("client_id = ?", c.ID).Delete(&models.ClientCharge{}).Error; err != nil {
			return err
		}
		return igual(tx.Where("id = ?", c.ID).Delete(&models.Client{}))
	})
}

// ── Lo último que se cambió ─────────────────────────────────────────────────

func localHistorial(p *pedido) string {
	var as []models.AuditLog
	p.te.db.Where("action IN ('CREATE','UPDATE','DELETE')").Order("created_at desc").Limit(12).Find(&as)
	if len(as) == 0 {
		return "No hay cambios anotados."
	}
	var l []string
	for _, a := range as {
		l = append(l, a.CreatedAt.In(zonaRD).Format("02/01 3:04 PM")+": "+a.Description)
	}
	return lista("Últimos cambios:", l)
}

func (p *pedido) trae(campo string) bool {
	for _, c := range p.Cambios {
		if c.Campo == campo {
			return true
		}
	}
	return false
}

// sinUsar busca números que la persona escribió y no quedaron en ningún cambio, para decirlo
// en vez de guardar la mitad de lo que pidió sin avisar.
func (p *pedido) sinUsar(de string) []string {
	n := p.nuevoMsg()
	if telefonoDicho(p.nuevo) != "" || correoRe.MatchString(p.nuevo) {
		return nil
	}
	usado := normalizeMsg(de + " " + p.Nombre)
	for _, c := range p.Cambios {
		usado += " " + normalizeMsg(c.Valor)
	}
	var l []string
	for _, x := range numeros(n) {
		if !contieneNumero(usado, x) && !strings.Contains(usado, strconv.FormatFloat(x, 'f', -1, 64)) {
			l = append(l, "⚠️ No tomé el «"+strconv.FormatFloat(x, 'f', -1, 64)+"» que escribió. Si era otro cambio, dígame cuál.")
		}
	}
	return l
}
