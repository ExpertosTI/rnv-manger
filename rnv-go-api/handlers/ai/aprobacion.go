package ai

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Regla de la dueña del negocio: nada le llega a un cliente sin que una persona lo apruebe antes.
// El asistente solo PREPARA el envío. Sale cuando la persona pulsa Confirmar en el panel,
// lo que manda el código de un solo uso. El modelo no puede aprobar por su cuenta.

const aprobacionDura = 30 * time.Minute

type envioPendiente struct {
	enviar   func() map[string]interface{}
	vence    time.Time
	pregunta string
}

var (
	pendientesMu sync.Mutex
	pendientes   = map[string]envioPendiente{}
	confirmaRe   = regexp.MustCompile(`(?is)^\s*s[ií],?\s*confirmo:.*\(código (\d{8})\)\s*$`)
)

// pedirAprobacion guarda el envío y devuelve la pregunta para la persona.
func pedirAprobacion(pregunta, detalle string, enviar func() map[string]interface{}) map[string]interface{} {
	n, err := rand.Int(rand.Reader, big.NewInt(100000000))
	if err != nil {
		return map[string]interface{}{"success": false, "error": "no se pudo preparar la aprobación; no se envió nada"}
	}
	codigo := fmt.Sprintf("%08d", n.Int64())

	pendientesMu.Lock()
	now := time.Now()
	for k, p := range pendientes {
		if now.After(p.vence) {
			delete(pendientes, k)
		}
	}
	pendientesMu.Unlock()

	limpio := func(s string) string { return strings.ReplaceAll(s, ":::", "") }
	texto := ""
	if detalle != "" {
		texto = limpio(detalle) + "\n\n"
	}
	texto += fmt.Sprintf(":::confirm\n%s (código %s)\n:::", strings.Join(strings.Fields(limpio(pregunta)), " "), codigo)
	pendientesMu.Lock()
	pendientes[codigo] = envioPendiente{enviar: enviar, vence: now.Add(aprobacionDura), pregunta: texto}
	pendientesMu.Unlock()
	return map[string]interface{}{
		"success": false, "needConfirm": true, "pregunta": texto,
		"error": "No hecho: falta que la persona lo apruebe en el panel.",
	}
}

// tryAprobacion hace lo pendiente si el mensaje es la confirmación con su código.
func tryAprobacion(message string) (string, bool) {
	m := confirmaRe.FindStringSubmatch(message)
	if m == nil {
		return "", false
	}
	return apruebaCodigo(m[1]), true
}

// descarta tira una tarjeta que la persona canceló o corrigió: ya no se puede confirmar.
func descarta(codigo string) {
	if codigo != "" {
		pendientesMu.Lock()
		delete(pendientes, codigo)
		pendientesMu.Unlock()
	}
}

func apruebaCodigo(codigo string) string {
	pendientesMu.Lock()
	p, ok := pendientes[codigo]
	delete(pendientes, codigo)
	pendientesMu.Unlock()
	if !ok || time.Now().After(p.vence) {
		return "Esa confirmación ya se usó o venció. No hice nada; pídamelo otra vez."
	}
	res := p.enviar()
	if done, _ := res["success"].(bool); done {
		out, _ := res["message"].(string)
		if out == "" {
			out = "Listo."
		}
		return "✅ " + out
	}
	e, _ := res["error"].(string)
	return "❌ No se pudo: " + e
}

// preguntasPendientes junta las preguntas de esta vuelta, para mostrarlas tal cual.
func preguntasPendientes(execs []executedFunction) string {
	var out []string
	for _, e := range execs {
		if q, _ := asToolResultMap(e.Result)["pregunta"].(string); q != "" {
			out = append(out, q)
		}
	}
	return strings.Join(out, "\n\n")
}

// listaPendientes muestra lo que espera aprobación, también lo que pidió otra IA por MCP.
func listaPendientes() string {
	pendientesMu.Lock()
	defer pendientesMu.Unlock()
	var out []string
	for _, p := range pendientes {
		if time.Now().Before(p.vence) {
			out = append(out, p.pregunta)
		}
	}
	if len(out) == 0 {
		return "No hay nada esperando su aprobación."
	}
	sort.Strings(out)
	if len(out) > 8 {
		out = out[:8]
	}
	return strings.Join(out, "\n\n")
}

// cambian son las herramientas que escriben algo. Ninguna corre sin que una persona confirme.
var cambian = map[string]bool{
	"odoo_create_product": true, "odoo_update_product": true, "rnv_create_client": true, "rnv_update_client": true,
	"rnv_assign_service": true, "rnv_create_payment": true, "rnv_service_control": true, "rnv_record_payment": true,
	"rnv_update_payment": true, "rnv_delete_payment": true, "rnv_schedule_task": true, "rnv_workflow": true, "rnv_complete_task": true,
	"rnv_create_service": true, "rnv_update_service": true, "rnv_scan_services": true, "rnv_send_email": true, "rnv_send_whatsapp": true,
	"rnv_create_affiliate_invite": true, "rnv_whatsapp_report": true, "rnv_billing_remind": true,
	"rnv_assign_collaborator": true, "rnv_link_whatsapp_contact": true,
}

// Estas ya preparan su propia pregunta, con el destino y el texto a la vista.
var preguntanSolas = map[string]bool{"rnv_send_email": true, "rnv_send_whatsapp": true, "rnv_billing_remind": true}

var soloPantalla = map[string]bool{"rnv_open_app": true}

// frena convierte un cambio pedido por la IA en una pregunta para la persona.
func (te *toolExecutor) frena(name string, args map[string]interface{}) map[string]interface{} {
	if te.external {
		return te.soloPanel()
	}
	var l []string
	for k, v := range args {
		l = append(l, fmt.Sprintf("%s: %s", k, cortaRunas(fmt.Sprint(v), 200)))
	}
	sort.Strings(l)
	que := name
	for _, d := range toolDeclarations() {
		if d.Name == name {
			que = strings.SplitN(d.Description, ".", 2)[0]
		}
	}
	return pedirAprobacion("¿Confirma este cambio? "+que, strings.Join(l, "\n"), func() map[string]interface{} {
		si := *te
		si.aprobado = true
		return asToolResultMap(si.execute(name, args).Result)
	})
}
