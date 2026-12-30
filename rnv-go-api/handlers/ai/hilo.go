package ai

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Hilo es lo que el asistente recuerda entre un mensaje y el siguiente: el pedido a medias,
// el dato que preguntó, la tarjeta que espera respuesta y de qué cliente se hablaba.
// Lo guarda la pantalla y vuelve en cada mensaje; aquí no se confía en él para cambiar nada:
// los nombres se buscan otra vez en la base y todo cambio exige su código de un solo uso.
type Hilo struct {
	Hacer    string   `json:"hacer,omitempty"`
	Cosa     string   `json:"cosa,omitempty"`
	Nombre   string   `json:"nombre,omitempty"`
	Otro     string   `json:"otro,omitempty"`
	Monto    float64  `json:"monto,omitempty"`
	Texto    string   `json:"texto,omitempty"`
	Cambios  []cambio `json:"cambios,omitempty"`
	Dicho    string   `json:"dicho,omitempty"`
	Falta    string   `json:"falta,omitempty"`
	Pregunta string   `json:"pregunta,omitempty"`
	Opciones []string `json:"opciones,omitempty"`
	Codigo   string   `json:"codigo,omitempty"`
	Cliente  string   `json:"cliente,omitempty"`
	// Repaso de cobros en marcha y los clientes que ya se vieron
	Repaso bool     `json:"repaso,omitempty"`
	Vistos []string `json:"vistos,omitempty"`
}

func (h Hilo) abierto() bool { return h.Hacer != "" && (h.Falta != "" || h.Codigo != "") }

var (
	siRe       = regexp.MustCompile(`^(si|sii+|s|ok|okey|okay|dale|claro|correcto|exacto|confirmo|confirmado|confirmar|confirma|hazlo|hagalo|adelante|perfecto|de acuerdo|esta bien|asi mismo|eso mismo|procede)( (si|dale|hazlo|hagalo|confirmo|correcto|por favor|gracias|claro|esta bien|asi|eso))*$`)
	noRe       = regexp.MustCompile(`^(no|nop|cancelar|cancela|cancelalo|dejalo|dejalo asi|olvidalo|ya no|no gracias|no lo hagas|no hagas nada|mejor no|nada|deja eso|no confirmo)$`)
	corrigeRe  = regexp.MustCompile(`^(no|mejor|perdon|digo|era|eran|es|son|corrige|corrijo|quise|me equivoque|ponlo|ponle|que sea|cambialo|y )\b`)
	preguntaRe = regexp.MustCompile(`^(cuanto|cuanta|quien|que|cual|cuales|dame|dime|lista|muestra\w*|como|donde|hay|ver|busca|anota|registra|crea|borra|elimina|cambia|agrega|reinicia|mandale|escribele)\b`)
	codigoRe   = regexp.MustCompile(`\(código (\d{8})\)`)
	ordinales  = map[string]int{"el primero": 1, "la primera": 1, "primero": 1, "el segundo": 2, "la segunda": 2, "segundo": 2, "el tercero": 3, "la tercera": 3, "tercero": 3, "el ultimo": -1, "la ultima": -1, "ultimo": -1}
)

func pelado(s string) string {
	return strings.Join(strings.Fields(soloLetras.ReplaceAllString(normalizeMsg(s), " ")), " ")
}

// falta deja la pregunta hecha, para que el próximo mensaje la complete.
func (p *pedido) falta(dato, pregunta string, opciones ...string) string {
	p.sigue.Falta, p.sigue.Pregunta, p.sigue.Opciones = dato, cortaRunas(pregunta, 160), opciones
	if len(opciones) > 0 {
		return pregunta + botones(opciones...)
	}
	return pregunta
}

// escoge entiende «el segundo», «2» o el nombre de una de las opciones que se mostraron.
func escoge(msg string, opciones []string) string {
	m := pelado(msg)
	i, ok := ordinales[m]
	if !ok {
		if n, err := strconv.Atoi(m); err == nil && n >= 1 && n <= len(opciones) {
			i, ok = n, true
		}
	}
	if ok && len(opciones) > 0 {
		if i == -1 {
			i = len(opciones)
		}
		if i <= len(opciones) {
			return opciones[i-1]
		}
	}
	for _, o := range opciones {
		if pelado(o) == m {
			return o
		}
	}
	if len(strings.Fields(m)) <= 5 {
		if r := parecidos(opciones, m, func(s string) string { return pelado(s) }); len(r) == 1 {
			return r[0]
		}
	}
	return ""
}

// completa llena el dato que faltaba sin preguntarle a la IA. false: que lo entienda la IA.
func (p *pedido) completa(h Hilo) bool {
	m := pelado(p.nuevo)
	corto := len(strings.Fields(m)) <= 5 && !preguntaRe.MatchString(m)
	switch h.Falta {
	case "nombre", "otro":
		v := escoge(p.nuevo, h.Opciones)
		if v == "" && corto && len(h.Opciones) == 0 && !corrigeRe.MatchString(m) {
			v = strings.Trim(strings.TrimSpace(p.nuevo), ".,!?")
			v = regexp.MustCompile(`(?i)^(a|de|para|al|del|el de|la de)\s+`).ReplaceAllString(v, "")
		}
		if v == "" {
			return false
		}
		if h.Falta == "nombre" {
			p.Nombre = v
		} else {
			p.Otro = v
		}
		return true
	case "monto":
		if n := numeros(p.nuevoMsg()); len(n) == 1 && corto {
			p.Monto = n[0]
			return true
		}
	case "cuando":
		_, ok := fechaDicha(p.nuevoMsg(), time.Now().In(zonaRD))
		return ok && len(strings.Fields(m)) <= 10
	case "texto":
		if m != "" && !preguntaRe.MatchString(m) {
			p.Texto = strings.TrimSpace(p.nuevo)
			return true
		}
	default: // campo:<cual>
		if c := strings.TrimPrefix(h.Falta, "campo:"); c != h.Falta && len(strings.Fields(m)) <= 12 && !preguntaRe.MatchString(m) {
			p.Cambios = ponCambio(p.Cambios, cambio{c, strings.TrimSpace(p.nuevo)})
			return true
		}
	}
	return false
}

func ponCambio(l []cambio, c cambio) []cambio {
	out := []cambio{}
	for _, x := range l {
		if x.Campo != c.Campo {
			out = append(out, x)
		}
	}
	return append(out, c)
}

// hereda junta lo que ya se sabía del pedido con lo que trae el mensaje nuevo.
func (p *pedido) hereda(h Hilo) {
	if p.Nombre == "" {
		p.Nombre = h.Nombre
	}
	if p.Cosa == "" {
		p.Cosa = h.Cosa
	}
	if p.Otro == "" {
		p.Otro = h.Otro
	}
	if p.Monto == 0 || !contieneNumero(p.nuevoMsg(), p.Monto) {
		p.Monto = h.Monto
	}
	if strings.TrimSpace(p.Texto) == "" {
		p.Texto = h.Texto
	}
	l := append([]cambio{}, h.Cambios...)
	for _, c := range p.Cambios {
		l = ponCambio(l, c)
	}
	p.Cambios = l
	// Lo nuevo va delante: al buscar un dato, gana lo último que dijo
	p.mensaje = cortaRunas(p.nuevo+" . "+h.Dicho, 1500)
	p.msg = normalizeMsg(p.mensaje)
	p.antes = normalizeMsg(h.Dicho)
}

// sigueEl dice si la ficha nueva completa o corrige la que estaba abierta.
func sigueEl(f fichaLocal, h Hilo, msg string) bool {
	if !h.abierto() || f.Hacer != h.Hacer || (f.Cosa != "" && h.Cosa != "" && f.Cosa != h.Cosa) {
		return false
	}
	if f.Nombre == "" || pelado(f.Nombre) == pelado(h.Nombre) || h.Nombre == "" {
		return true
	}
	// Otro nombre: es corrección solo si lo dice así, o si no trae datos propios porque eso era lo que faltaba
	return corrigeRe.MatchString(pelado(msg)) || (h.Falta == "nombre" && f.Monto == 0 && len(f.Cambios) == 0)
}

// ── Nombres escritos con prisa ──────────────────────────────────────────────

func distancia(a, b string) int {
	x, y := []rune(a), []rune(b)
	prev := make([]int, len(y)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(x); i++ {
		cur := make([]int, len(y)+1)
		cur[0] = i
		for j := 1; j <= len(y); j++ {
			c := 1
			if x[i-1] == y[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(y)]
}

// cercanos busca nombres casi iguales, del más parecido al menos.
func cercanos[T any](todos []T, q string, nombre func(T) string) []T {
	type nota struct {
		x T
		d int
	}
	qs := strings.Fields(pelado(q))
	var ns []nota
	for _, x := range todos {
		palabras := append(strings.Fields(pelado(nombre(x))), strings.ReplaceAll(pelado(nombre(x)), " ", ""))
		total, ok := 0, len(qs) > 0
		for _, w := range append([]string{}, qs...) {
			mejor := 99
			for _, n := range palabras {
				mejor = min(mejor, distancia(w, n))
			}
			tope := 0
			if l := len(w); l >= 7 {
				tope = 2
			} else if l >= 4 {
				tope = 1
			}
			ok, total = ok && mejor <= tope, total+mejor
		}
		if !ok { // «altaluz» por «Alta Luz»
			junto := strings.Join(qs, "")
			if d := distancia(junto, strings.ReplaceAll(pelado(nombre(x)), " ", "")); len(junto) >= 5 && d <= 1 {
				ok, total = true, d
			}
		}
		if ok {
			ns = append(ns, nota{x, total})
		}
	}
	sort.SliceStable(ns, func(i, j int) bool { return ns[i].d < ns[j].d })
	var out []T
	for _, n := range ns {
		if n.d == ns[0].d {
			out = append(out, n.x)
		}
	}
	return out
}

// ── Números como se escriben ────────────────────────────────────────────────

func numeros(msg string) []float64 {
	var out []float64
	for _, n := range numeroRe.FindAllStringIndex(msg, -1) {
		v, err := strconv.ParseFloat(strings.ReplaceAll(msg[n[0]:n[1]], ",", ""), 64)
		if err != nil {
			continue
		}
		if r := strings.TrimSpace(msg[n[1]:]); strings.HasPrefix(r, "mil") && !strings.HasPrefix(r, "millon") || strings.HasPrefix(msg[n[1]:], "k") {
			v *= 1000
		}
		out = append(out, v)
	}
	return out
}

func contieneNumero(msg string, v float64) bool {
	for _, n := range numeros(msg) {
		if n == v {
			return true
		}
	}
	return false
}

// loQueCrea dice qué cosa deja hecha cada orden de crear.
var loQueCrea = map[string]string{"registrar_pago": "pago", "crear_tarea": "tarea", "crear_cliente": "cliente", "crear_servicio": "servicio", "crear_cobro": "cobro"}

// sinGuardar: si lo que se corrige todavía espera confirmación, el cambio va sobre esa tarjeta
// y no sobre algo ya guardado («mejor a las 5», «era en efectivo»).
func sinGuardar(f fichaLocal, h Hilo) fichaLocal {
	cosa, crea := loQueCrea[h.Hacer]
	if !crea || !h.abierto() || f.Hacer != "cambiar" || f.Cosa != cosa {
		return f
	}
	if n := pelado(f.Nombre); n != "" && n != pelado(h.Nombre) && !(cosa == "tarea" && strings.Contains(pelado(h.Texto), n)) {
		return f
	}
	g := fichaLocal{Hacer: h.Hacer, Nombre: h.Nombre}
	for _, c := range f.Cambios {
		if strings.TrimSpace(c.Valor) == "" {
			continue
		}
		switch c.Campo {
		case "monto", "cuota":
			if l := numeros(normalizeMsg(c.Valor)); len(l) > 0 {
				g.Monto = l[0]
			}
		case "nombre":
			if cosa == "tarea" {
				g.Texto = c.Valor
			} else {
				g.Nombre = c.Valor
			}
		case "cliente":
			if cosa == "servicio" {
				g.Otro = c.Valor
			} else {
				g.Nombre = c.Valor
			}
		case "concepto", "notas":
			g.Texto = c.Valor
		}
	}
	return g
}
