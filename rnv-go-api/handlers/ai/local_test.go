package ai

import (
	"testing"
	"time"
)

func TestFechas(t *testing.T) {
	a := time.Date(2026, 12, 26, 20, 0, 0, 0, zonaRD) // sábado
	for m, q := range map[string]string{
		"llamar a rosa manana a las 3": "2026-12-27 15:00", "el lunes a las 10 de la manana": "2026-12-28 10:00",
		"el 5 de enero": "2027-01-05 09:00", "15/01 a las 8:30 pm": "2027-01-15 20:30", "pasado manana": "2026-12-28 09:00",
		"en 2 horas": "2026-12-26 22:00", "el sabado": "2027-01-02 09:00", "el dia 3 a las 9 de la noche": "2027-01-03 21:00",
		"llamar a rosa": "", "31/02": "", "hoy a las 7 de la noche": "",
	} {
		f, ok := fechaDicha(m, a)
		if got := f.Format("2006-01-02 15:04"); (q == "" && ok) || (q != "" && (!ok || got != q)) {
			t.Errorf("%q: %s %v, quería %q", m, got, ok, q)
		}
	}
}

func TestDatosDichos(t *testing.T) {
	p := &pedido{fichaLocal: fichaLocal{Monto: 3500}, msg: "juan pago 3,500 pesos"}
	if p.montoDicho() != 3500 || p.moneda("USD") != "DOP" {
		t.Error("monto o moneda")
	}
	p.Monto = 9000
	if p.montoDicho() != 0 {
		t.Error("aceptó un monto inventado")
	}
	if telefonoDicho("su numero es 829-555-1234") != "18295551234" || telefonoDicho("cuota 2500") != "" {
		t.Error("teléfono")
	}
	if dicho("Coca Cola", "cuanto debe coca") != "" || dicho("Coca", "cuanto debe coca") != "Coca" {
		t.Error("nombre")
	}
}

func TestNadaCambiaSinConfirmar(t *testing.T) {
	for n := range cambian {
		te := &toolExecutor{external: true}
		if !preguntanSolas[n] && asToolResultMap(te.execute(n, map[string]interface{}{"amount": 1}).Result)["success"] != false {
			t.Error(n)
		}
	}
	for _, d := range toolDeclarations() {
		for _, w := range []string{"_create", "_update", "_delete", "_send", "_assign", "_link", "_control", "_record", "_schedule", "_complete", "_remind"} {
			if len(d.Name) > 0 && contiene(d.Name, w) && !cambian[d.Name] && d.Name != "rnv_list_scheduled_tasks" {
				t.Error("cambia sin pedir permiso:", d.Name)
			}
		}
	}
}

func contiene(s, w string) bool { return containsAny(s, w) }

func TestSinFecha(t *testing.T) {
	for m, q := range map[string]string{"Llamar a Rosa mañana a las 3": "Llamar a Rosa", "Pagar 500 el lunes": "Pagar 500", "Visitar la tienda de la noche": "Visitar la tienda",
		"Revisión de José el 5 de enero a las 10 de la mañana": "Revisión de José", "Cotizar a Zav": "Cotizar a Zav"} {
		if g := sinFecha(m); g != q {
			t.Errorf("%q: %q", m, g)
		}
	}
}

func TestDiaDePago(t *testing.T) {
	for m, q := range map[string]string{"cambiale el dia de pago a rey plaza para el 15": "15", "pon que coca pague los dias 5": "5", "el dia de cobro de coca es el 28": "28"} {
		if r := diaPagoRe.FindStringSubmatch(m); r == nil || r[1] != q {
			t.Error(m, r)
		}
	}
}
