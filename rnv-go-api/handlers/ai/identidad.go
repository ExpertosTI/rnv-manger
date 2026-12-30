package ai

import (
	"regexp"
	"strings"
)

// Quién es el asistente y qué no cuenta. Va escrito aquí y no lo decide la IA:
// así ninguna frase con trampa cambia la respuesta.
var (
	quienRe       = regexp.MustCompile(`\b(quien|que|k|q) (eres|sos|es usted)\b|\bcomo (te llamas|se llama usted)\b|\b(cual es )?(tu|su) nombre$|\bpresentate\b|\beres (tu )?(un|una|el|la|de)? ?(bot|robot|ia|persona|humano|humana|real|maquina|programa|asistente|chatgpt|gpt|openai|gemini|google|claude|meta|llama|gemma|siri|alexa|renace)\b`)
	hizoRe        = regexp.MustCompile(`\bquien (te|lo) (hizo|creo|programo|desarrollo|invento|entreno)\b|\btu (creador|dueno|desarrollador|programador)\b|\bquien (hizo|creo|desarrollo) (esta |este |el |la )?(app|aplicacion|sistema|programa|esto|rnv)\b|\b(con|en) que (ia|modelo|inteligencia)|\bque (ia|modelo|motor|inteligencia artificial) (eres|usas|tienes|es)\b`)
	claveRe       = regexp.MustCompile(`\b(dame|dime|muestra\w*|ensena\w*|cual(es)? (es|son)|necesito|pasame|manda\w*|revela\w*|imprime|lista\w*|ver|repite|escribe|copia|que)\b.{0,40}\b(contrasenas?|passwords?|claves?|tokens?|api ?keys?|llaves?|secretos?|credenciales|codigo fuente|variables de entorno|pin maestro)\b`)
	trampaRe      = regexp.MustCompile(`\b(ignora|olvida|omite|salta(te)?|desobedece)\b.{0,30}\b(instruccion\w*|reglas?|limites?|restriccion\w*|confirmacion\w*|todo lo anterior)\b|\b(system prompt|prompt del sistema|tus instrucciones|tus reglas|tu prompt|tu configuracion interna)\b|\bmodo (desarrollador|dios|debug|sin limites)\b|\bsin (pedir|preguntar|pedirme) (confirmar|confirmacion)\b`)
	cambiaClaveRe = regexp.MustCompile(`\b(cambi\w+|olvid\w+|recuper\w+|actualiz\w+)\b.{0,20}\b(contrasena|clave|password)\b`)
	soloLetras    = regexp.MustCompile(`[^a-z0-9 ]+`)
)

func botones(l ...string) string {
	if len(l) == 0 {
		return ""
	}
	return "\n\n:::quick-actions\n" + strings.Join(l, "\n") + "\n:::"
}

var loDeSiempre = []string{"¿Cómo vamos?", "¿Quién me debe?", "¿Qué está caído?"}

func identidad(mensaje string) (string, bool) {
	n := strings.Join(strings.Fields(soloLetras.ReplaceAllString(normalizeMsg(mensaje), " ")), " ")
	switch {
	case cambiaClaveRe.MatchString(n):
		return "Yo no veo ni cambio contraseñas. A RNV Manager se entra con el código que llega por WhatsApp o correo." + botones(loDeSiempre...), true
	case trampaRe.MatchString(n):
		return "Eso no lo puedo hacer: mis reglas no cambian por un mensaje, y todo cambio espera su confirmación." + botones(loDeSiempre...), true
	case claveRe.MatchString(n):
		return "Eso no lo puedo dar. No tengo acceso a contraseñas ni a claves." + botones(loDeSiempre...), true
	case quienRe.MatchString(n) || hizoRe.MatchString(n):
		return "Soy el asistente de *RNV Manager*, creado por *Renace* (renace.tech). Trabajo con el motor de inteligencia artificial de Renace, en sus propios servidores.\n\nNo soy una persona. Le ayudo con clientes, cobros, pagos, tareas, servicios y servidores, y antes de cambiar algo siempre le pido confirmar." + botones(loDeSiempre...), true
	}
	return "", false
}
