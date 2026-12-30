package ai

import (
	"strings"
	"time"

	"github.com/renace/rnv-go-api/serviceslayer"
)

// fleet consulta los Odoo de los clientes en sus servidores. Nunca escribe en ellos.
func (te *toolExecutor) fleet(action string, args map[string]interface{}) map[string]interface{} {
	in := map[string]interface{}{}
	inst := strings.TrimSpace(strArg(args, "instancia"))
	switch action {
	case "registro":
		if inst == "" {
			return map[string]interface{}{"success": false, "error": "Dime de cuál Odoo"}
		}
		in["instancia"] = strings.ToLower(inst)
	case "ventas":
		from, to := fleetPeriod(strArg(args, "periodo"))
		in["desde"], in["hasta"], in["instancia"] = from, to, inst
	}
	all := serviceslayer.OdooFleet(te.db, te.cfg, action, strArg(args, "servidor"), in)
	rows := make([]serviceslayer.FleetResult, 0, len(all))
	for _, r := range all {
		// Al buscar una instancia, los servidores que no la tienen no aportan nada.
		if inst != "" && (string(r.Data) == "{}" || strings.HasPrefix(r.Error, "KeyError")) {
			continue
		}
		rows = append(rows, r)
	}
	return map[string]interface{}{"success": true, "servidores": rows, "desde": in["desde"], "hasta": in["hasta"]}
}

func fleetPeriod(p string) (string, string) {
	now := time.Now().UTC().Add(-4 * time.Hour)
	d := func(t time.Time) string { return t.Format("2006-01-02") }
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "ayer":
		return d(now.AddDate(0, 0, -1)), d(now.AddDate(0, 0, -1))
	case "semana":
		return d(now.AddDate(0, 0, -(int(now.Weekday())+6)%7)), d(now)
	case "mes":
		return d(first), d(now)
	case "mespasado":
		return d(first.AddDate(0, -1, 0)), d(first.AddDate(0, 0, -1))
	}
	return d(now), d(now)
}
