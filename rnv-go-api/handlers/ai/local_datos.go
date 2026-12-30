package ai

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

const topeLista = 15

func plural(n int64, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return fmt.Sprintf("%d %s", n, varios)
}

// lista une las líneas y dice cuántas quedaron fuera.
func lista(titulo string, lineas []string) string {
	resto := len(lineas) - topeLista
	if resto > 0 {
		lineas = lineas[:topeLista]
	}
	out := titulo
	if len(lineas) > 0 {
		out += "\n• " + strings.Join(lineas, "\n• ")
	}
	if resto > 0 {
		out += fmt.Sprintf("\n…y %d más, en el panel.", resto)
	}
	return out
}

func dinero(cl models.Client, monto float64) string {
	cur := cl.Currency
	if cur == "" {
		cur = "USD"
	}
	return fmt.Sprintf("%.2f %s", monto, cur)
}

func activos(db *gorm.DB, busca string) []models.Client {
	q := db.Where("is_active = true").Order("name asc")
	if busca != "" {
		q = q.Where("name ILIKE ?", "%"+busca+"%")
	}
	var out []models.Client
	q.Find(&out)
	return out
}

func estado(s string) string {
	switch strings.ToLower(s) {
	case "running", "online", "active", "up", "healthy":
		return "funcionando"
	case "stopped", "offline", "down", "exited":
		return "apagado"
	case "", "unknown":
		return "sin revisar"
	}
	return s
}

func localResumen(db *gorm.DB, _ string) string {
	var c, v, s int64
	db.Model(&models.Client{}).Where("is_active = true").Count(&c)
	db.Model(&models.VPS{}).Count(&v)
	db.Model(&models.Service{}).Count(&s)
	_, caidos := serviceslayer.ListOfflineServices(db)
	deben := 0
	for _, cl := range activos(db, "") {
		if o, _, m := serviceslayer.ClientOverdueInfo(db, cl, time.Now()); o && m > 0 {
			deben++
		}
	}
	return fmt.Sprintf("Hola. Tiene %s, %s y %s.\nAtrasados en el pago: %d. Marcados como caídos: %d.",
		plural(c, "cliente activo", "clientes activos"), plural(v, "servidor", "servidores"), plural(s, "servicio", "servicios"), deben, caidos)
}

func localClientes(db *gorm.DB, busca string) string {
	cls := activos(db, busca)
	if busca == "" {
		var l []string
		for _, c := range cls {
			l = append(l, c.Name)
		}
		return lista(fmt.Sprintf("Tiene %s:", plural(int64(len(cls)), "cliente activo", "clientes activos")), l)
	}
	if len(cls) == 0 {
		return "No encontré un cliente activo llamado " + busca + "."
	}
	var l []string
	for _, c := range cls {
		l = append(l, strings.TrimPrefix(fichaDe(db, c), "• "))
	}
	return lista("Esto es lo que tengo:", l)
}

func fichaDe(db *gorm.DB, c models.Client) string {
	t := fmt.Sprintf("• *%s*: %s, cuota %s, paga: %s", c.Name, serviceslayer.BillingCycleLabel(c), dinero(c, serviceslayer.ClientChargeAmount(c)), serviceslayer.FormatDueDescription(c))
	if !c.IsActive {
		return t + ". Está desactivado."
	}
	if o, d, m := serviceslayer.ClientOverdueInfo(db, c, time.Now()); o && m > 0 {
		t += fmt.Sprintf(", con %s de atraso", plural(int64(d), "día", "días"))
	}
	return t
}

func localDeudas(db *gorm.DB, busca string) string {
	type fila struct {
		texto  string
		dias   int
		nombre string
	}
	var fs []fila
	tot := map[string]float64{}
	for _, c := range activos(db, busca) {
		o, d, m := serviceslayer.ClientOverdueInfo(db, c, time.Now())
		if !o || m <= 0 {
			continue
		}
		cur := c.Currency
		if cur == "" {
			cur = "USD"
		}
		tot[cur] += m
		fs = append(fs, fila{fmt.Sprintf("*%s*: %s, %s de atraso", c.Name, dinero(c, m), plural(int64(d), "día", "días")), d, c.Name})
	}
	if len(fs) == 0 {
		if busca != "" {
			return "No veo una deuda atrasada de " + busca + "."
		}
		return "Ningún cliente está atrasado."
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].dias > fs[j].dias })
	var l, t []string
	for _, f := range fs {
		l = append(l, f.texto)
	}
	for k, v := range tot {
		t = append(t, fmt.Sprintf("%.2f %s", v, k))
	}
	sort.Strings(t)
	var b []string
	for _, f := range fs[:min(len(fs), 2)] {
		b = append(b, "Anota un pago de "+f.nombre)
	}
	b = append(b, "Próximos cobros")
	return lista(fmt.Sprintf("Deben %s, en total %s:", plural(int64(len(fs)), "cliente", "clientes"), strings.Join(t, " y ")), l) + botones(b...)
}

func localAgenda(db *gorm.DB, _ string) string {
	rd := time.FixedZone("RD", -4*3600)
	hoy := time.Now().In(rd)
	ini := time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, rd)
	type fila struct {
		dia   string
		texto string
	}
	var fs []fila
	for _, c := range activos(db, "") {
		for i := 0; i < 8; i++ {
			d := ini.AddDate(0, 0, i)
			due := serviceslayer.ClientDueDate(c, d)
			if m := serviceslayer.ClientChargeAmount(c); m > 0 && c.PaymentDay > 0 && due.Format("2006-01-02") == d.Format("2006-01-02") && !serviceslayer.ClientPaidForPeriod(db, c, due) {
				fs = append(fs, fila{d.Format("2006-01-02"), fmt.Sprintf("%s: cobro a *%s*, %s", d.Format("02/01"), c.Name, dinero(c, m))})
			}
		}
	}
	var ts []models.ScheduledTask
	db.Where("status = 'pending' AND scheduled_at >= ? AND scheduled_at < ?", ini, ini.AddDate(0, 0, 8)).Find(&ts)
	for _, t := range ts {
		h := t.ScheduledAt.In(rd)
		fs = append(fs, fila{h.Format("2006-01-02"), fmt.Sprintf("%s: %s", h.Format("02/01 3:04 PM"), t.Title)})
	}
	if len(fs) == 0 {
		return "No hay cobros ni tareas en los próximos 7 días."
	}
	sort.SliceStable(fs, func(i, j int) bool { return fs[i].dia < fs[j].dia })
	var l []string
	for _, f := range fs {
		l = append(l, f.texto)
	}
	return lista("Próximos 7 días:", l)
}

func localServidores(db *gorm.DB, busca string) string {
	q := db.Order("name asc")
	if busca != "" {
		q = q.Where("name ILIKE ?", "%"+busca+"%")
	}
	var vs []models.VPS
	q.Find(&vs)
	var l []string
	for _, v := range vs {
		l = append(l, fmt.Sprintf("*%s*: %s", v.Name, estado(v.Status)))
	}
	return lista(fmt.Sprintf("Encontré %s:", plural(int64(len(vs)), "servidor", "servidores")), l)
}

func localServicios(db *gorm.DB, busca string) string {
	q := db.Order("name asc")
	if busca != "" {
		q = q.Where("name ILIKE ?", "%"+busca+"%")
	}
	var ss []models.Service
	q.Find(&ss)
	var l []string
	for _, s := range ss {
		l = append(l, fmt.Sprintf("*%s*: %s", s.Name, estado(s.Status)))
	}
	return lista(fmt.Sprintf("Encontré %s:", plural(int64(len(ss)), "servicio", "servicios")), l)
}

func localCaidos(db *gorm.DB, _ string) string {
	ss, n := serviceslayer.ListOfflineServices(db)
	if n == 0 {
		return "No hay servicios marcados como caídos."
	}
	var l []string
	for _, s := range ss {
		l = append(l, fmt.Sprint(s["name"]))
	}
	sort.Strings(l)
	return lista(fmt.Sprintf("RNV tiene %s:", plural(int64(n), "servicio marcado como caído", "servicios marcados como caídos")), l)
}
