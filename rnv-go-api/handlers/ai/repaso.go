package ai

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

// El repaso de cobros: el asistente saluda una vez al día, dice quién debe y va cliente por cliente:
// ¿ya pagó?, ¿le aviso?, falta el WhatsApp, ¿es en pesos o en dólares? No usa la IA para moverse,
// y todo lo que cambia o envía sale con su tarjeta de confirmar, como siempre.

var (
	saludaRe  = regexp.MustCompile(`^(repaso de hoy|repaso del dia)$`)
	empiezaRe = regexp.MustCompile(`^(repaso|repasar|hacer el repaso|vamos( a)? (uno por uno|repasar)|uno por uno|repas\w+ (los )?cobros|(sigue|seguir|sigamos)( con)? el repaso)$`)
	luegoRe   = regexp.MustCompile(`^(ahora no|luego|despues|mas tarde)$`)
	pagoYaRe  = regexp.MustCompile(`^((si )?(ya )?(me )?pago|si|si ya|ya|anota el pago)$`)
	avisaleRe = regexp.MustCompile(`^(avisale|avisale por whatsapp|escribele|mandale|notificale|recuerdale|mandale el aviso|no|todavia no|aun no|no ha pagado|no todavia|todavia no ha pagado)$`)
	numeroYa  = regexp.MustCompile(`^(ponle|agrega|pon|cambia)(le)? (el |su )?(whatsapp|telefono|numero)$`)
	otraMonRe = regexp.MustCompile(`^(es|son|ponlo|ponla|cobra|cobro|cambialo|paga)( todo)? (en|a) (pesos|dolares)$`)
	saltaRe   = regexp.MustCompile(`^(siguiente|el siguiente|salta|saltalo|saltar|pasa|otro|proximo|el proximo|sigue|seguir|continua)$`)
	acabaRe   = regexp.MustCompile(`^(terminar|termina|terminar el repaso|para|parar|basta|ya esta|hasta ahi|salir)$`)
)

type atrasado struct {
	c     models.Client
	dias  int
	monto float64
}

func atrasados(db *gorm.DB) []atrasado {
	var l []atrasado
	for _, c := range activos(db, "") {
		if o, d, m := serviceslayer.ClientOverdueInfo(db, c, time.Now()); o && m > 0 {
			l = append(l, atrasado{c, d, m})
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].dias > l[j].dias })
	return l
}

func saludo(ahora time.Time) string {
	switch h := ahora.Hour(); {
	case h < 12:
		return "Buenos días."
	case h < 19:
		return "Buenas tardes."
	}
	return "Buenas noches."
}

// saludoDelDia es lo primero que dice al conectarse.
func saludoDelDia(db *gorm.DB) string {
	ahora := time.Now().In(zonaRD)
	l := atrasados(db)
	tot, sin, nuevos := map[string]float64{}, 0, 0
	for _, a := range l {
		tot[orDefecto(a.c.Currency, "USD")] += a.monto
		if strings.TrimSpace(derefStr(a.c.Phone)) == "" {
			sin++
		}
		if a.dias <= 7 {
			nuevos++
		}
	}
	var out []string
	if len(l) > 0 {
		var t []string
		for k, v := range tot {
			t = append(t, plata(v, k))
		}
		sort.Strings(t)
		out = append(out, fmt.Sprintf("Por cobrar: %s de %s", strings.Join(t, " y "), plural(int64(len(l)), "cliente", "clientes")))
		if nuevos > 0 {
			out = append(out, "Vencieron esta semana: "+plural(int64(nuevos), "cliente", "clientes"))
		}
		if sin > 0 {
			out = append(out, "Sin WhatsApp anotado: "+plural(int64(sin), "cliente", "clientes"))
		}
	}
	fin := time.Date(ahora.Year(), ahora.Month(), ahora.Day()+1, 0, 0, 0, 0, ahora.Location())
	var ts []models.ScheduledTask
	db.Where("status = 'pending' AND scheduled_at < ?", fin).Order("scheduled_at asc").Limit(3).Find(&ts)
	for _, t := range ts {
		out = append(out, "Tarea para hoy: "+t.Title)
	}
	if _, caidos := serviceslayer.ListOfflineServices(db); caidos > 0 {
		out = append(out, fmt.Sprintf("Marcados como caídos: %d", caidos))
	}
	r := saludo(ahora)
	if len(out) == 0 {
		return r + " Nadie debe y no hay nada pendiente para hoy."
	}
	r += " Esto es lo de hoy:\n• " + strings.Join(out, "\n• ")
	if len(l) == 0 {
		return r + botones(loDeSiempre...)
	}
	return r + "\n¿Vamos cliente por cliente? Usted me dice si ya pagó o si le aviso." + botones("Vamos uno por uno", "¿Quién me debe?", "Ahora no")
}

// tarjetaRepaso enseña al cliente que toca, con lo que se puede hacer.
func tarjetaRepaso(db *gorm.DB, h Hilo) (string, Hilo) {
	l := atrasados(db)
	visto := map[string]bool{}
	for _, id := range h.Vistos {
		visto[id] = true
	}
	var toca *atrasado
	faltan := 0
	for i := range l {
		if visto[l[i].c.ID] {
			continue
		}
		faltan++
		if toca == nil || l[i].c.ID == h.Cliente {
			toca = &l[i]
		}
	}
	if toca == nil {
		if len(l) == 0 {
			return "Repaso terminado: ya nadie debe.", Hilo{}
		}
		return fmt.Sprintf("Repaso terminado. Quedan %s por cobrar.", plural(int64(len(l)), "cliente", "clientes")) + botones("¿Quién me debe?", "Pagos de hoy"), Hilo{}
	}
	c := toca.c
	s := Hilo{Repaso: true, Vistos: h.Vistos, Cliente: c.ID}
	cur := orDefecto(c.Currency, "USD")
	t := fmt.Sprintf("*%s*%s\n• Debe: %s, %s de atraso", c.Name, map[bool]string{true: ", es el último.", false: fmt.Sprintf(". Faltan %d.", faltan)}[faltan == 1],
		plata(toca.monto, cur), plural(int64(toca.dias), "día", "días"))
	tel := strings.TrimSpace(derefStr(c.Phone))
	t += "\n• WhatsApp: " + orDefecto(tel, "falta ponerlo")
	var pago models.Payment
	if db.Where("client_id = ? AND status = 'completed'", c.ID).Order("date desc").First(&pago).Error == nil {
		t += "\n• Último pago: " + nombrePago(pago)
	}
	var av models.Notification
	if db.Where("metadata->>'clientId' = ? AND metadata->>'type' = 'overdue_email'", c.ID).Order("created_at desc").First(&av).Error == nil {
		t += "\n• Último aviso: " + av.CreatedAt.In(zonaRD).Format("02/01/2006")
	}
	b := []string{"Ya pagó", "Avísale por WhatsApp"}
	if tel == "" {
		b[1] = "Ponle el WhatsApp"
	}
	if cur == "DOP" {
		b = append(b, "Es en dólares")
	} else {
		b = append(b, "Es en pesos")
	}
	return t + "\n¿Ya le pagó?" + botones(append(b, "Siguiente", "Terminar")...), s
}

// repaso atiende los mensajes del repaso. ok=false: el mensaje es otra cosa y sigue su camino normal.
func repaso(db *gorm.DB, cfg *config.Config, req chatRequest) (string, []executedFunction, Hilo, bool) {
	h, m := req.Contexto, pelado(req.Message)
	if req.external { // por WhatsApp no se cambia nada
		return "", nil, h, false
	}
	switch {
	case saludaRe.MatchString(m):
		descarta(h.Codigo)
		return saludoDelDia(db), nil, Hilo{Hacer: "repaso"}, true
	case !h.Repaso && (empiezaRe.MatchString(m) || h.Hacer == "repaso" && (siRe.MatchString(m) || m == "vamos")):
		descarta(h.Codigo)
		t, s := tarjetaRepaso(db, Hilo{Repaso: true})
		return t, nil, s, true
	case !h.Repaso:
		if (luegoRe.MatchString(m) || h.Hacer == "repaso" && noRe.MatchString(m)) && !h.abierto() {
			return "Está bien. Cuando quiera, escriba *repaso* y lo hacemos.", nil, Hilo{Cliente: h.Cliente}, true
		}
		return "", nil, h, false
	case acabaRe.MatchString(m) || luegoRe.MatchString(m):
		descarta(h.Codigo)
		return "Listo, lo dejamos aquí. Para seguir, escriba *repaso*.", nil, Hilo{Cliente: h.Cliente}, true
	case saltaRe.MatchString(m) || empiezaRe.MatchString(m):
		descarta(h.Codigo)
		if saltaRe.MatchString(m) {
			h.Vistos = append(h.Vistos, h.Cliente)
		}
		t, s := tarjetaRepaso(db, h)
		return t, nil, s, true
	case noRe.MatchString(m) && h.abierto():
		descarta(h.Codigo)
		t, s := tarjetaRepaso(db, h)
		return "No cambié nada.\n" + t, nil, s, true
	}
	if h.Codigo != "" && siRe.MatchString(m) {
		return "", nil, h, false // lo aprueba runChat
	}
	var c models.Client
	if db.First(&c, "id = ?", h.Cliente).Error != nil {
		t, s := tarjetaRepaso(db, h)
		return t, nil, s, true
	}
	p := entiende(db, cfg, req)
	switch {
	case pagoYaRe.MatchString(m):
		p.fichaLocal = fichaLocal{Hacer: "registrar_pago"}
	case numeroYa.MatchString(m), avisaleRe.MatchString(m) && strings.TrimSpace(derefStr(c.Phone)) == "":
		p.fichaLocal = fichaLocal{Hacer: "cambiar", Cosa: "cliente"}
		s := Hilo{Repaso: true, Vistos: h.Vistos, Cliente: c.ID, Hacer: "cambiar", Cosa: "cliente"}
		t := p.falta("campo:telefono", "¿Cuál es el WhatsApp de "+c.Name+"? Escríbalo completo.", numerosDe(p, c.Name)...)
		s.Falta, s.Pregunta, s.Opciones = p.sigue.Falta, p.sigue.Pregunta, p.sigue.Opciones
		if len(s.Opciones) > 0 {
			t = strings.Replace(t, "Escríbalo completo.", "Encontré esto en los contactos; si no es, escríbalo.", 1)
		}
		return t, nil, s, true
	case avisaleRe.MatchString(m):
		p.fichaLocal = fichaLocal{Hacer: "recordar_cobro"}
	case otraMonRe.MatchString(m):
		p.fichaLocal = fichaLocal{Hacer: "cambiar", Cosa: "cliente", Cambios: []cambio{{"moneda", otraMonRe.FindStringSubmatch(m)[4]}}}
	default:
		return "", nil, h, false
	}
	t, hecho, s := p.responde(h, time.Now(), "repaso")
	return t, hecho, s, true
}

// numerosDe busca en los contactos de WhatsApp de Renace a alguien con ese nombre. Solo lo sugiere: la persona escoge.
func numerosDe(p *pedido, nombre string) []string {
	cs, err := serviceslayer.FetchWhatsAppContacts(p.te.db, p.te.cfg, nombre, 3)
	if err != nil {
		return nil
	}
	var l []string
	for _, c := range cs {
		if v := telefonoDicho(c.Number); v != "" {
			l = append(l, cortaRunas(orDefecto(c.Name, c.PushName), 24)+": "+v)
		}
	}
	return l
}

// sigueRepaso, después de confirmar algo, pasa al próximo cliente (o enseña el mismo si solo se corrigió un dato).
func sigueRepaso(db *gorm.DB, h Hilo, hecho string) (string, Hilo) {
	if strings.HasPrefix(hecho, "✅") {
		switch h.Hacer {
		case "registrar_pago", "recordar_cobro", "desactivar_cliente", "borrar":
			h.Vistos = append(h.Vistos, h.Cliente)
		}
	}
	t, s := tarjetaRepaso(db, h)
	return hecho + "\n" + t, s
}
