package ai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"gorm.io/gorm"
)

// Motor propio de Renace (llama.cpp). El modelo es pequeño: solo llena una ficha con lo que
// la persona quiere. Los nombres, montos y fechas los comprueba el programa contra el mensaje y la base,
// y los datos los escribe el programa. Todo cambio o envío espera el botón Confirmar.
type fichaLocal struct {
	Hacer   string   `json:"hacer"`
	Cosa    string   `json:"cosa,omitempty"`
	Nombre  string   `json:"nombre"`
	Otro    string   `json:"otro,omitempty"`
	Monto   float64  `json:"monto,omitempty"`
	Texto   string   `json:"texto,omitempty"`
	Cambios []cambio `json:"cambios,omitempty"`
}

type pedido struct {
	fichaLocal
	te      *toolExecutor
	nuevo   string // el último mensaje, tal como lo escribió la persona
	antes   string // lo que ya había dicho para este mismo pedido, sin acentos
	mensaje string // las dos cosas juntas, primero lo nuevo
	msg     string // mensaje sin acentos y en minúscula

	pagina                    *models.Client // la ficha que tiene abierta
	paginaServicio, paginaVPS string
	vieneDe                   string // el cliente del que se venía hablando
	sigue                     Hilo   // lo que hay que recordar para el próximo mensaje
	actor, ip                 *string
}

func (p *pedido) nuevoMsg() string    { return normalizeMsg(p.nuevo) }
func (p *pedido) antesYnuevo() string { return pelado(p.mensaje) }

type habilidad struct {
	nombre, descripcion string
	cambia              bool
	responde            func(p *pedido) string
}

const noSe = "no_se"

func conBase(f func(*gorm.DB, string) string) func(*pedido) string {
	return func(p *pedido) string { return f(p.te.db, p.Nombre) }
}

// Se llena en init para que las respuestas puedan usar la propia lista.
var habilidades []habilidad

func init() {
	habilidades = []habilidad{
		{"resumen", "saludo o cómo va el negocio en general", false, conBase(localResumen)},
		{"ayuda", "qué puede hacer el asistente", false, localAyuda},
		{"clientes", "lista de clientes, o los datos e información de uno (nombre)", false, localFicha},
		{"deudas", "quién debe o está atrasado y cuánto", false, conBase(localDeudas)},
		{"agenda", "tareas pendientes y cobros de los próximos días", false, conBase(localAgenda)},
		{"pagos", "pagos ya recibidos, de todos o de un cliente", false, localPagos},
		{"finanzas", "ingresos fijos, gastos y ganancia", false, localFinanzas},
		{"servidores", "servidores o VPS y su estado", false, conBase(localServidores)},
		{"servicios", "servicios, sistemas o páginas de los clientes", false, conBase(localServicios)},
		{"caidos", "qué está caído o apagado", false, conBase(localCaidos)},
		{"revisar_pagina", "comprobar ahora si una página o dominio abre (nombre: el dominio)", false, localPagina},
		{"ventas_odoo", "cuánto vendió un negocio en su Odoo hoy, ayer, esta semana o este mes", false, localVentas},
		{"colaboradores", "colaboradores o afiliados y sus comisiones", false, localColaboradores},
		{"contacto_whatsapp", "buscar el número de WhatsApp de alguien (nombre)", false, localContacto},
		{"por_aprobar", "qué cambios o envíos esperan aprobación", false, func(p *pedido) string { return listaPendientes() }},
		{"historial", "qué se ha cambiado últimamente en el sistema", false, localHistorial},
		{"registrar_pago", "anotar que un cliente pagó (nombre, monto)", true, hacePago},
		{"crear_tarea", "crear tarea, cita o recordatorio (texto: qué hay que hacer)", true, haceTarea},
		{"completar_tarea", "marcar una tarea como hecha (texto: cuál)", true, cierraTarea},
		{"crear_cliente", "agregar un cliente nuevo (nombre, monto: cuota)", true, haceCliente},
		{"crear_servicio", "agregar un servicio, sistema o página nueva (nombre: el servicio, otro: el cliente)", true, haceServicio},
		{"crear_cobro", "agregarle a un cliente un cobro nuevo aparte de su cuota (nombre: cliente, monto, texto: por qué)", true, haceCobro},
		{"cambiar", "cambiar, corregir, mover, subir o bajar un dato que ya existe (cosa, nombre: de cuál, cambios)", true, cambia},
		{"borrar", "borrar, eliminar, quitar o cancelar algo (cosa, nombre: de cuál)", true, borra},
		{"desactivar_cliente", "desactivar, pausar o dar de baja un cliente (nombre)", true, pausaCliente},
		{"reactivar_cliente", "volver a activar un cliente (nombre)", true, reactivaCliente},
		{"asignar_servicio", "ponerle un servicio a un cliente (nombre: cliente, otro: servicio)", true, asignaServicio},
		{"reiniciar", "reiniciar un servicio o sistema (nombre)", true, reinicia},
		{"recordar_cobro", "avisarle a un cliente que tiene un pago atrasado (nombre)", true, recuerdaCobro},
		{"escribir_whatsapp", "mandar un WhatsApp a un cliente (nombre, texto: el mensaje)", true, escribeWhatsApp},
		{"escribir_correo", "mandar un correo a un cliente (nombre, texto: el mensaje)", true, escribeCorreo},
	}
}

func promptLocal() string {
	var b strings.Builder
	b.WriteString("Atiendes a la persona dueña de RNV Manager, que maneja clientes, cobros, servidores y sistemas. Llena la ficha con lo que pide en su ÚLTIMO mensaje, sin inventar.\n\nhacer es una de estas:\n")
	for _, h := range habilidades {
		b.WriteString("- " + h.nombre + ": " + h.descripcion + "\n")
	}
	b.WriteString(`- no_se: otra cosa

nombre: el nombre propio de cliente, negocio, servidor o servicio que menciona, tal como lo escribe. Si sigue hablando del mismo de antes, usa ese. Si no hay, vacío.
cosa: qué se cambia o borra. cliente (sus datos y su cuota), cobro (un cobro aparte de la cuota), pago (dinero ya recibido), tarea, servicio (sistema o página) o servidor.
cambios: cada dato nuevo que da, con campo y valor. Solo lo que dice; si no dice el valor, déjalo vacío.
otro: el servicio en asignar_servicio, el cliente en crear_servicio. monto: la cantidad de dinero que escribe, o 0. texto: solo para tareas, mensajes y conceptos, con sus palabras y sin la fecha.

Si hay un pedido abierto y el último mensaje lo completa o lo corrige, repite hacer, cosa y nombre, y pon el dato nuevo. Si pide otra cosa, olvida ese pedido.

Ejemplos:
"y coca cuánto debe" -> {"hacer":"deudas","nombre":"coca"}
"dame los datos de Coca" -> {"hacer":"clientes","nombre":"Coca"}
"ya Juan Pérez me pagó 3500" -> {"hacer":"registrar_pago","nombre":"Juan Pérez","monto":3500}
"recuérdame llamar a Rosa mañana a las 3" -> {"hacer":"crear_tarea","nombre":"","texto":"llamar a Rosa"}
"ya llamé a Rosa" -> {"hacer":"completar_tarea","nombre":"","texto":"llamar a Rosa"}
"cuánto vendió altamar ayer" -> {"hacer":"ventas_odoo","nombre":"altamar"}
"está arriba renace.tech?" -> {"hacer":"revisar_pagina","nombre":"renace.tech"}
"dile a Rosa que ya está listo su sistema" -> {"hacer":"escribir_whatsapp","nombre":"Rosa","texto":"Ya está listo su sistema"}
"súbele la cuota a Coca a 60" -> {"hacer":"cambiar","cosa":"cliente","nombre":"Coca","cambios":[{"campo":"cuota","valor":"60"}]}
"Coca ahora se llama Coca Import y paga los 15" -> {"hacer":"cambiar","cosa":"cliente","nombre":"Coca","cambios":[{"campo":"nombre","valor":"Coca Import"},{"campo":"dia_pago","valor":"15"}]}
"el pago de Rosa no fue 500, fueron 700" -> {"hacer":"cambiar","cosa":"pago","nombre":"Rosa","cambios":[{"campo":"monto","valor":"700"}]}
"pasa lo de llamar a Rosa para el lunes" -> {"hacer":"cambiar","cosa":"tarea","nombre":"llamar a Rosa","cambios":[{"campo":"fecha","valor":"el lunes"}]}
"ponle coca.com a la página de Coca" -> {"hacer":"cambiar","cosa":"servicio","nombre":"Coca","cambios":[{"campo":"direccion","valor":"coca.com"}]}
"cambia el teléfono de Rosa" -> {"hacer":"cambiar","cosa":"cliente","nombre":"Rosa","cambios":[{"campo":"telefono","valor":""}]}
"borra el último pago de Coca" -> {"hacer":"borrar","cosa":"pago","nombre":"Coca"}

Responde solo con el JSON de la ficha.`)
	return b.String()
}

type localMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// enOrden escribe los campos en el orden dado. El motor los pide en ese orden y todas las clases
// tienen que empezar por "hacer"; un map de Go los ordena por letra y dejaría fuera las que llevan "cosa".
type par struct {
	k string
	v interface{}
}
type enOrden []par

func (o enOrden) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, x := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(x.k)
		v, err := json.Marshal(x.v)
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func esquemaFicha() map[string]interface{} {
	// Cada clase de pedido llena solo sus campos: contesta más rápido y no inventa de más.
	campos := map[string]map[string]interface{}{
		"nombre": {"type": "string", "maxLength": 80}, "otro": {"type": "string", "maxLength": 80},
		"monto": {"type": "number"}, "texto": {"type": "string", "maxLength": 400},
		"cosa": {"type": "string", "enum": []string{"cliente", "cobro", "pago", "tarea", "servicio", "servidor"}},
		"cambios": {"type": "array", "maxItems": 5, "items": map[string]interface{}{"type": "object", "additionalProperties": false, "required": []string{"campo", "valor"},
			"properties": enOrden{{"campo", map[string]interface{}{"type": "string", "enum": []string{"nombre", "empresa", "telefono", "correo", "notas", "cuota", "monto", "moneda", "ciclo",
				"dia_pago", "mes", "etapa", "colaborador", "comision", "fecha", "metodo", "concepto", "direccion", "costo", "cliente", "tipo", "proveedor", "estado"}}},
				{"valor", map[string]interface{}{"type": "string", "maxLength": 200}}}}},
	}
	clase := func(hacer []string, extra ...string) map[string]interface{} {
		props, pide := enOrden{{"hacer", map[string]interface{}{"type": "string", "enum": hacer}}}, []string{"hacer"}
		for _, e := range extra {
			props, pide = append(props, par{e, campos[e]}), append(pide, e)
		}
		return map[string]interface{}{"type": "object", "additionalProperties": false, "properties": props, "required": pide}
	}
	lleva := map[string]string{"registrar_pago": "monto", "crear_cliente": "monto", "asignar_servicio": "otro", "crear_servicio": "otro",
		"crear_cobro": "cobro", "cambiar": "cambios", "borrar": "cosa",
		"crear_tarea": "texto", "completar_tarea": "texto", "escribir_whatsapp": "texto", "escribir_correo": "texto"}
	grupos := map[string][]string{"": {noSe}}
	for _, h := range habilidades {
		grupos[lleva[h.nombre]] = append(grupos[lleva[h.nombre]], h.nombre)
	}
	return map[string]interface{}{"anyOf": []interface{}{
		clase(grupos[""], "nombre"), clase(grupos["monto"], "nombre", "monto"), clase(grupos["otro"], "nombre", "otro"), clase(grupos["texto"], "nombre", "texto"),
		clase(grupos["cobro"], "nombre", "monto", "texto"), clase(grupos["cambios"], "cosa", "nombre", "cambios"), clase(grupos["cosa"], "cosa", "nombre")}}
}

func pedirFicha(url string, msgs []localMsg) (fichaLocal, error) {
	var f fichaLocal
	raw, _ := json.Marshal(map[string]interface{}{
		"model": "gemma-4-e4b", "messages": msgs, "temperature": 0, "max_tokens": 260, "cache_prompt": true,
		"chat_template_kwargs": map[string]interface{}{"enable_thinking": false},
		"response_format": map[string]interface{}{"type": "json_schema", "json_schema": map[string]interface{}{
			"name": "ficha", "strict": true, "schema": esquemaFicha()}},
	})
	client := &http.Client{Timeout: 80 * time.Second}
	resp, err := client.Post(strings.TrimRight(url, "/")+"/v1/chat/completions", "application/json", bytes.NewReader(raw))
	if err != nil {
		return f, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var r struct {
		Choices []struct {
			Message localMsg `json:"message"`
		} `json:"choices"`
	}
	if resp.StatusCode != 200 || json.Unmarshal(data, &r) != nil || len(r.Choices) == 0 {
		return f, fmt.Errorf("motor propio HTTP %d", resp.StatusCode)
	}
	return leeFicha(r.Choices[0].Message.Content)
}

var hacerRe = regexp.MustCompile(`"hacer"\s*:\s*"(\w+)"`)

// leeFicha rescata lo que se pidió aunque la ficha llegue cortada. Un cambio exige la ficha completa.
func leeFicha(t string) (fichaLocal, error) {
	var f fichaLocal
	err := json.Unmarshal([]byte(t), &f)
	if err == nil {
		return f, nil
	}
	log.Printf("[AI] ficha cortada: %q", cortaRunas(t, 160))
	if m := hacerRe.FindStringSubmatch(t); m != nil {
		for _, h := range habilidades {
			if h.nombre == m[1] && !h.cambia {
				return fichaLocal{Hacer: h.nombre}, nil
			}
		}
		if m[1] == noSe {
			return fichaLocal{Hacer: noSe}, nil
		}
	}
	return fichaLocal{}, err
}

func entiende(db *gorm.DB, cfg *config.Config, req chatRequest) *pedido {
	te := newToolExecutor(db, cfg)
	te.external = req.external
	p := &pedido{te: te, nuevo: req.Message, mensaje: req.Message, msg: normalizeMsg(req.Message), actor: req.actor, ip: req.ip, vieneDe: req.Contexto.Cliente}
	// En el repaso manda el cliente que toca, no la página que haya detrás
	if m := entityPathRe.FindStringSubmatch(req.URL); len(m) == 3 && !req.Contexto.Repaso {
		switch m[1] {
		case "clients":
			var c models.Client
			if db.First(&c, "id = ?", m[2]).Error == nil {
				p.pagina = &c
			}
		case "services":
			p.paginaServicio = m[2]
		case "vps":
			p.paginaVPS = m[2]
		}
	}
	p.sigue.Cliente = req.Contexto.Cliente
	return p
}

// runLocal contesta con el motor propio. entendido=false cuando no hay una habilidad para eso.
func runLocal(db *gorm.DB, cfg *config.Config, req chatRequest) (texto string, hecho []executedFunction, sigue Hilo, entendido bool, err error) {
	inicio, h := time.Now(), req.Contexto
	p := entiende(db, cfg, req)

	// Si solo faltaba un dato, se completa sin preguntarle a la IA
	if h.abierto() && h.Falta != "" {
		p.fichaLocal = fichaLocal{Hacer: h.Hacer}
		p.hereda(h)
		if p.completa(h) {
			texto, hecho, sigue = p.responde(h, inicio, "sin IA")
			return texto, hecho, sigue, true, nil
		}
		p = entiende(db, cfg, req)
	}

	url := os.Getenv("RNV_CEREBRO_URL")
	if url == "" {
		return "", nil, h, false, fmt.Errorf("sin motor propio")
	}
	// Los últimos intercambios, para seguir el hilo sin llenar la memoria del modelo
	hist := req.History
	if req.external && len(hist) >= 2 {
		hist = hist[2:] // instrucción fija del canal
	}
	if len(hist) > 4 {
		hist = hist[len(hist)-4:]
	}
	var charla []string
	for _, m := range hist {
		quien := "Persona"
		if m.Role == "model" || m.Role == "assistant" {
			quien = "Asistente"
		}
		if t := stripRichBlocks(m.Content); t != "" {
			charla = append(charla, quien+": "+cortaRunas(t, 220))
		}
	}
	ultimo := "Último mensaje: " + cortaRunas(req.Message, 900)
	if h.abierto() {
		b, _ := json.Marshal(fichaLocal{h.Hacer, h.Cosa, h.Nombre, h.Otro, h.Monto, cortaRunas(h.Texto, 200), h.Cambios})
		estaba := "Se le mostró para que confirme."
		if h.Falta != "" {
			estaba = "Se le preguntó: " + h.Pregunta
		}
		ultimo = "Pedido abierto: " + string(b) + "\n" + estaba + "\n\n" + ultimo
	}
	if len(charla) > 0 {
		ultimo = "Antes:\n" + strings.Join(charla, "\n") + "\n\n" + ultimo
	}
	f, err := pedirFicha(url, []localMsg{{Role: "system", Content: promptLocal()}, {Role: "user", Content: ultimo}})
	if err != nil {
		return "", nil, h, false, err
	}
	// Solo vale un nombre que la persona escribió de verdad en la charla
	todo := normalizeMsg(strings.Join(charla, " ") + " " + h.Dicho + " " + h.Nombre + " " + h.Otro + " " + req.Message)
	f.Nombre, f.Otro = dicho(f.Nombre, todo), dicho(f.Otro, todo)
	if d := diaDePago(normalizeMsg(req.Message)); d != "" && f.Hacer == "cambiar" && (f.Cosa == "cliente" || f.Cosa == "cobro") {
		f.Cambios = ponDia(f.Cambios, d)
	}
	corrige := f.Hacer == "cambiar"
	f = sinGuardar(f, h)
	corrige = corrige && f.Hacer != "cambiar"
	f.Nombre, f.Otro = dicho(f.Nombre, todo), dicho(f.Otro, todo)
	p.fichaLocal = f
	if corrige || sigueEl(f, h, req.Message) {
		p.hereda(h)
		descarta(h.Codigo)
	}
	if p.Hacer == noSe && p.Nombre != "" && len(parecidos(activos(db, ""), p.Nombre, nombreCliente)) > 0 {
		// Nombró a un cliente sin decir qué quiere: se le muestra lo que hay
		p.Hacer = "clientes"
	}
	if p.Hacer == noSe {
		return "Eso no lo puedo hacer desde aquí todavía.\n\n" + localAyuda(p), nil, Hilo{Cliente: h.Cliente, Repaso: h.Repaso, Vistos: h.Vistos}, false, nil
	}
	texto, hecho, sigue = p.responde(h, inicio, "con IA")
	return texto, hecho, sigue, true, nil
}

// responde hace lo que dice la ficha y deja anotado por dónde va la conversación.
func (p *pedido) responde(h Hilo, inicio time.Time, como string) (string, []executedFunction, Hilo) {
	for _, hb := range habilidades {
		if hb.nombre != p.Hacer {
			continue
		}
		if hb.cambia && p.te.external {
			return "Eso se hace desde el panel de RNV Manager, para que usted lo confirme.", nil, Hilo{Cliente: h.Cliente}
		}
		texto := hb.responde(p)
		log.Printf("[AI] motor propio: %s %s, %s en %.1fs", hb.nombre, p.Cosa, como, time.Since(inicio).Seconds())
		s := Hilo{Cliente: p.sigue.Cliente, Repaso: h.Repaso, Vistos: h.Vistos}
		if m := codigoRe.FindStringSubmatch(texto); m != nil && hb.cambia {
			s.Codigo = m[1]
		}
		if s.Codigo != "" || p.sigue.Falta != "" {
			s.Falta, s.Pregunta, s.Opciones = p.sigue.Falta, p.sigue.Pregunta, p.sigue.Opciones
			s.Hacer, s.Cosa, s.Nombre, s.Otro, s.Monto, s.Texto, s.Cambios = p.Hacer, p.Cosa, p.Nombre, p.Otro, p.Monto, p.Texto, p.Cambios
			s.Dicho = cortaRunas(p.mensaje, 1200)
		}
		return texto, []executedFunction{{Name: "local_" + hb.nombre, Result: map[string]interface{}{"success": true}}}, s
	}
	return localAyuda(p), nil, Hilo{Cliente: h.Cliente}
}

func cortaRunas(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// dicho devuelve el nombre solo si todas sus palabras se escribieron en la charla.
func dicho(nombre, charla string) string {
	nombre = strings.TrimSpace(nombre)
	for _, w := range strings.Fields(normalizeMsg(nombre)) {
		if !strings.Contains(charla, w) {
			return ""
		}
	}
	return nombre
}

// ponDia asegura el día de pago que la persona escribió, aunque la IA lo haya tomado por dinero o lo haya saltado.
func ponDia(l []cambio, d string) []cambio {
	var out []cambio
	for _, c := range l {
		if n := numeros(normalizeMsg(c.Valor)); (c.Campo == "cuota" || c.Campo == "monto") && len(n) > 0 && contieneNumero(d, n[0]) {
			continue
		}
		out = append(out, c)
	}
	return ponCambio(out, cambio{"dia_pago", d})
}
