package ai

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/middleware"
	"github.com/renace/rnv-go-api/models"
	"gorm.io/gorm"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatMessage = ChatMessage

type chatRequest struct {
	Message string        `json:"message"`
	History []ChatMessage `json:"history"`
	URL     string        `json:"url"`
	// Lo que el asistente recuerda de la conversación; lo devuelve la pantalla en cada mensaje
	Contexto Hilo `json:"contexto"`

	actor, ip *string
	external  bool // viene del webhook de WhatsApp: no puede preparar ni aprobar envíos
}

// Una llave rechazada no se vuelve a probar en cada mensaje.
var geminiDescansa atomic.Int64

func geminiSirve(cfg *config.Config) bool {
	return cfg.GeminiAPIKey != "" && time.Now().Unix() > geminiDescansa.Load()
}

var entityPathRe = regexp.MustCompile(`^/(clients|vps|services)/([a-zA-Z0-9_-]+)`)

func Chat(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cfg.GeminiAPIKey == "" && os.Getenv("RNV_CEREBRO_URL") == "" {
			c.JSON(http.StatusForbidden, gin.H{
				"success": false,
				"error":   "GEMINI_API_KEY no configurada. Añádela al .env del servidor.",
			})
			return
		}

		var req chatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
			return
		}
		if req.Message == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "message requerido"})
			return
		}

		// Cap history to keep tokens under control
		if len(req.History) > 8 {
			req.History = req.History[len(req.History)-8:]
		}

		req.actor, req.ip = middleware.GetActorEmail(c), middleware.GetClientIP(c)
		if req.actor == nil {
			if n, _ := c.Get("username"); n != nil {
				if v, _ := n.(string); v != "" {
					req.actor = &v
				}
			}
		}
		response, executed, sigue, err := runChat(db, cfg, req)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"success":           true,
			"response":          response,
			"executedFunctions": executed,
			"contexto":          sigue,
			"cambio":            strings.HasPrefix(response, "✅ "),
		})
	}
}

func runChat(db *gorm.DB, cfg *config.Config, req chatRequest) (string, []executedFunction, Hilo, error) {
	h := req.Contexto
	limpio := Hilo{Cliente: h.Cliente, Repaso: h.Repaso, Vistos: h.Vistos}
	corto := pelado(req.Message)
	// Aprobación de algo ya preparado: solo desde el panel, nunca por el webhook
	if !req.external {
		if response, ok := tryAprobacion(req.Message); ok {
			response, sigue := trasConfirmar(db, h, limpio, response)
			return response, nil, sigue, nil
		}
		if h.Codigo != "" && siRe.MatchString(corto) {
			response, sigue := trasConfirmar(db, h, limpio, apruebaCodigo(h.Codigo))
			return response, nil, sigue, nil
		}
		if response, hecho, sigue, ok := repaso(db, cfg, req); ok {
			return response, hecho, sigue, nil
		}
	}
	if noRe.MatchString(corto) && (h.abierto() || strings.HasPrefix(corto, "cancel")) {
		descarta(h.Codigo)
		return "Listo, lo dejamos así. No cambié nada.", nil, limpio, nil
	}
	if siRe.MatchString(corto) && !h.abierto() {
		return "No tengo nada esperando su respuesta. ¿Qué necesita?" + botones(loDeSiempre...), nil, limpio, nil
	}
	if response, ok := identidad(req.Message); ok {
		return response, nil, h, nil
	}

	// El motor propio va primero. Gemini solo ayuda con lo que el propio no sabe, y si su llave sirve.
	texto, hecho, sigue, entendido, lerr := runLocal(db, cfg, req)
	if lerr != nil {
		log.Printf("[AI] motor propio: %v", lerr)
		// Sin motor, lo de avisar un cobro se entiende por las palabras
		if response, executed, ok := tryFastPath(db, cfg, req.Message, req.external); ok {
			return response, executed, limpio, nil
		}
	}
	if entendido || (lerr == nil && !geminiSirve(cfg)) {
		return texto, hecho, sigue, nil
	}
	if !geminiSirve(cfg) {
		return "", nil, h, fmt.Errorf("El asistente está ocupado. Espere un minuto y pruebe otra vez.")
	}

	gemini := newGeminiClient(cfg.GeminiAPIKey, cfg.GeminiModel)
	executor := newToolExecutor(db, cfg)
	executor.external = req.external

	contents := buildContents(req)
	tools := []geminiTool{{FunctionDeclarations: toolDeclarations()}}
	sysPrompt := systemPrompt + pageContext(db, req.URL)

	var allExecuted []executedFunction
	const maxTurns = 6

	for turn := 0; turn < maxTurns; turn++ {
		genReq := geminiRequest{
			SystemInstruction: &geminiContent{
				Role:  "user",
				Parts: []geminiPart{{Text: sysPrompt}},
			},
			Contents: contents,
			Tools:    tools,
			ToolConfig: &toolConfig{
				FunctionCallingConfig: functionCallingConfig{Mode: "AUTO"},
			},
		}

		resp, err := gemini.generate(genReq)
		if err != nil {
			if !isRetryableGeminiErr(err) {
				geminiDescansa.Store(time.Now().Add(6 * time.Hour).Unix())
			}
			if len(allExecuted) == 0 && lerr == nil {
				return texto, hecho, limpio, nil
			}
			return "", allExecuted, h, fmt.Errorf("%s", friendlyGeminiError(err))
		}

		candidate := resp.Candidates[0].Content
		calls := extractFunctionCalls(candidate)

		if len(calls) == 0 {
			text := extractText(candidate)
			if text == "" {
				text = "Listo. ¿En qué más le ayudo?"
			}
			return text, allExecuted, limpio, nil
		}

		contents = append(contents, candidate)

		responseParts := make([]geminiPart, 0, len(calls))
		for _, call := range calls {
			if call.Args == nil {
				call.Args = map[string]interface{}{}
			}
			exec := executor.execute(call.Name, call.Args)
			allExecuted = append(allExecuted, exec)
			responseParts = append(responseParts, geminiPart{
				FunctionResponse: &functionResponse{
					Name:     call.Name,
					Response: compactToolResult(call.Name, exec.Result),
				},
			})
		}

		// Hay envíos esperando aprobación: se pregunta tal cual, sin que el modelo lo reescriba
		if q := preguntasPendientes(allExecuted); q != "" {
			return q, allExecuted, limpio, nil
		}

		contents = append(contents, geminiContent{
			Role:  "user",
			Parts: responseParts,
		})
	}

	return "He ejecutado varias operaciones. ¿Necesita algo más?", allExecuted, limpio, nil
}

// trasConfirmar sigue con el repaso, o deja la conversación en el cliente que se acaba de crear.
func trasConfirmar(db *gorm.DB, h, limpio Hilo, hecho string) (string, Hilo) {
	if h.Repaso && db != nil {
		return sigueRepaso(db, h, hecho)
	}
	if h.Hacer != "crear_cliente" || db == nil {
		return hecho, limpio
	}
	var c models.Client
	if db.Where("name = ?", h.Nombre).Order("created_at desc").First(&c).Error == nil {
		limpio.Cliente = c.ID
	}
	return hecho, limpio
}

func buildContents(req chatRequest) []geminiContent {
	var contents []geminiContent

	for _, msg := range req.History {
		if msg.Content == "" {
			continue
		}
		// Strip rich-block markup from history to save tokens
		content := stripRichBlocks(msg.Content)
		if content == "" {
			continue
		}
		role := msg.Role
		if role != "user" && role != "model" {
			if role == "assistant" {
				role = "model"
			} else {
				continue
			}
		}
		// Truncate very long history messages
		if len(content) > 600 {
			content = content[:600] + "…"
		}
		contents = append(contents, geminiContent{
			Role:  role,
			Parts: []geminiPart{{Text: content}},
		})
	}

	contents = append(contents, geminiContent{
		Role:  "user",
		Parts: []geminiPart{{Text: req.Message}},
	})
	return contents
}

func stripRichBlocks(s string) string {
	re := regexp.MustCompile(`:::[\w][\w-]*\n[\s\S]*?:::`)
	return strings.TrimSpace(re.ReplaceAllString(s, ""))
}

func pageContext(db *gorm.DB, url string) string {
	if url == "" {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n\nCONTEXTO DE PÁGINA:\nEl usuario está en: ")
	b.WriteString(url)

	matches := entityPathRe.FindStringSubmatch(url)
	if len(matches) == 3 {
		entity, id := matches[1], matches[2]
		switch entity {
		case "clients":
			var c models.Client
			if err := db.Select("id, name, email, monthly_fee, annual_fee, billing_cycle, total_monthly_cost, payment_day, payment_month, is_active").
				First(&c, "id = ?", id).Error; err == nil {
				b.WriteString("\nCliente actual: ")
				b.WriteString(c.Name)
				b.WriteString(" (id=")
				b.WriteString(c.ID)
				b.WriteString(")")
				if c.Email != nil {
					b.WriteString(", email=")
					b.WriteString(*c.Email)
				}
			}
		case "vps":
			var v models.VPS
			if err := db.Select("id, name, ip_address, status, monthly_cost, provider").
				First(&v, "id = ?", id).Error; err == nil {
				b.WriteString("\nVPS actual: ")
				b.WriteString(v.Name)
				b.WriteString(" (id=")
				b.WriteString(v.ID)
				b.WriteString(", ip=")
				b.WriteString(v.IPAddress)
				b.WriteString(", status=")
				b.WriteString(v.Status)
				b.WriteString(")")
			}
		case "services":
			var s models.Service
			if err := db.Select("id, name, type, status, monthly_cost").
				First(&s, "id = ?", id).Error; err == nil {
				b.WriteString("\nServicio actual: ")
				b.WriteString(s.Name)
				b.WriteString(" (id=")
				b.WriteString(s.ID)
				b.WriteString(", type=")
				b.WriteString(s.Type)
				b.WriteString(")")
			}
		}
	}

	b.WriteString("\nUsa este contexto para responder sin pedir IDs que ya conoces.")
	return b.String()
}

// ProcessChatMessage allows other packages (e.g. WhatsApp webhook) to process AI messages directly
func ProcessChatMessage(db *gorm.DB, cfg *config.Config, message string, history []ChatMessage, url string, hilo Hilo) (string, []executedFunction, Hilo, error) {
	texto, hecho, sigue, err := runChat(db, cfg, chatRequest{
		Message:  message,
		History:  history,
		URL:      url,
		Contexto: hilo,

		external: true,
	})
	return paraWhatsApp(texto), hecho, sigue, err
}

var bloqueRe = regexp.MustCompile(`:::[\w][\w-]*\n([\s\S]*?)\n?:::`)

// paraWhatsApp pasa los botones a una lista: en el teléfono no hay dónde tocarlos.
func paraWhatsApp(t string) string {
	return strings.TrimSpace(bloqueRe.ReplaceAllStringFunc(t, func(b string) string {
		return "• " + strings.Join(strings.Split(strings.TrimSpace(bloqueRe.FindStringSubmatch(b)[1]), "\n"), "\n• ")
	}))
}
