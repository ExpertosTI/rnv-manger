package whatsapp

import (
	"crypto/subtle"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/handlers/ai"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

// EntradaRequest es un mensaje de WhatsApp que el Odoo de Renace le pasa a RNV.
// La instancia de WhatsApp avisa a Odoo; Odoo solo reenvía lo que empieza con "RNV".
type EntradaRequest struct {
	Numero string `json:"numero"`
	Texto  string `json:"texto"`
}

type charla struct {
	mensajes []ai.ChatMessage
	ultima   time.Time
	hilo     ai.Hilo
}

var (
	charlasMu sync.Mutex
	charlas   = map[string]charla{}
)

const charlaDura = 30 * time.Minute

// numeroAutorizado: solo la línea de la empresa y WHATSAPP_NOTIFY_NUMBERS.
func numeroAutorizado(wc serviceslayer.WhatsAppConfig, numero string) bool {
	n := serviceslayer.FormatWhatsAppRecipient(numero)
	if n == "" {
		return false
	}
	if n == wc.OwnerNumber {
		return true
	}
	for _, x := range wc.NotifyNums {
		if n == x {
			return true
		}
	}
	return false
}

// Entrante recibe un mensaje ya filtrado. Exige la clave compartida y un número autorizado.
func Entrante(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	clave := os.Getenv("RNV_ENTRADA_CLAVE")
	return func(c *gin.Context) {
		if len(clave) < 24 || subtle.ConstantTimeCompare([]byte(c.GetHeader("X-RNV-Clave")), []byte(clave)) != 1 {
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "no autorizado"})
			return
		}
		var req EntradaRequest
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Texto) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "texto requerido"})
			return
		}
		if !numeroAutorizado(serviceslayer.ResolveWhatsAppConfig(db, cfg), req.Numero) {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "número no autorizado"})
			return
		}
		c.JSON(http.StatusAccepted, gin.H{"success": true})
		go responder(db, cfg, serviceslayer.FormatWhatsAppRecipient(req.Numero), strings.TrimSpace(req.Texto))
	}
}

func responder(db *gorm.DB, cfg *config.Config, numero, texto string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[WhatsApp RNV] error inesperado: %v", r)
		}
	}()
	charlasMu.Lock()
	ch := charlas[numero]
	if time.Since(ch.ultima) > charlaDura {
		ch = charla{}
	}
	previos := append([]ai.ChatMessage(nil), ch.mensajes...)
	charlasMu.Unlock()

	history := append([]ai.ChatMessage{
		{Role: "user", Content: "Instrucción del sistema: este mensaje llega por WhatsApp de la persona dueña. Responde corto y claro, en español sencillo, con formato de WhatsApp. No uses bloques :::."},
		{Role: "model", Content: "Entendido."},
	}, previos...)

	resp, executed, hilo, err := ai.ProcessChatMessage(db, cfg, texto, history, "", ch.hilo)
	if err != nil {
		log.Printf("[WhatsApp RNV] el asistente falló: %v", err)
		resp = "No pude responder ahora. Intente de nuevo en un momento."
	}
	resp = strings.TrimSpace(resp)
	if resp == "" {
		return
	}
	if err := serviceslayer.SendWhatsApp(db, cfg, numero, "🖥️ *RNV Manager*\n"+resp); err != nil {
		log.Printf("[WhatsApp RNV] no se pudo responder: %v", err)
		return
	}
	log.Printf("[WhatsApp RNV] respondido (%d acciones)", len(executed))

	charlasMu.Lock()
	ch.mensajes = append(previos, ai.ChatMessage{Role: "user", Content: texto}, ai.ChatMessage{Role: "model", Content: resp})
	if len(ch.mensajes) > 6 {
		ch.mensajes = ch.mensajes[len(ch.mensajes)-6:]
	}
	ch.ultima, ch.hilo = time.Now(), hilo
	charlas[numero] = ch
	charlasMu.Unlock()
}
