package ai

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/middleware"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

// MCP por internet: las mismas habilidades del asistente para Claude, Cursor u otra IA.
// Entra solo con un token de servicio. El token de consulta no ve los cambios; con el de administración
// los cambios y envíos quedan esperando la aprobación de una persona en el panel.

type rpcPedido struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

var versionesMCP = map[string]bool{"2024-11-05": true, "2025-03-26": true, "2025-06-18": true}

func MCP(db *gorm.DB, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, _ := c.Get("isServiceToken"); ok != true {
			c.JSON(http.StatusForbidden, gin.H{"success": false, "error": "Entre con un token de servicio"})
			return
		}
		var r rpcPedido
		if err := c.ShouldBindJSON(&r); err != nil || r.JSONRPC != "2.0" {
			c.JSON(http.StatusBadRequest, gin.H{"jsonrpc": "2.0", "id": nil, "error": gin.H{"code": -32600, "message": "Pedido no válido"}})
			return
		}
		if len(r.ID) == 0 || string(r.ID) == "null" {
			c.Status(http.StatusAccepted)
			return
		}
		bien := func(v interface{}) { c.JSON(http.StatusOK, gin.H{"jsonrpc": "2.0", "id": r.ID, "result": v}) }
		mal := func(code int, m string) {
			c.JSON(http.StatusOK, gin.H{"jsonrpc": "2.0", "id": r.ID, "error": gin.H{"code": code, "message": m}})
		}
		rol, _ := c.Get("userRole")
		admin := rol == "admin" || rol == "superadmin"

		switch r.Method {
		case "initialize":
			var p struct {
				V string `json:"protocolVersion"`
			}
			_ = json.Unmarshal(r.Params, &p)
			if !versionesMCP[p.V] {
				p.V = "2025-06-18"
			}
			bien(gin.H{"protocolVersion": p.V, "capabilities": gin.H{"tools": gin.H{}},
				"serverInfo":   gin.H{"name": "rnv-manager", "version": "2.0.0"},
				"instructions": "Clientes, cobros, servidores, servicios y Odoo de Renace. Los cambios y envíos quedan pendientes hasta que una persona los apruebe en RNV Manager; no se pueden aprobar desde aquí."})
		case "ping":
			bien(gin.H{})
		case "tools/list":
			out := []gin.H{}
			for _, d := range toolDeclarations() {
				if soloPantalla[d.Name] || (cambian[d.Name] && !admin) {
					continue
				}
				desc := d.Description
				if cambian[d.Name] {
					desc += " Queda pendiente de aprobar en el panel."
				}
				out = append(out, gin.H{"name": d.Name, "description": desc, "inputSchema": d.Parameters,
					"annotations": gin.H{"readOnlyHint": !cambian[d.Name]}})
			}
			bien(gin.H{"tools": out})
		case "tools/call":
			var p struct {
				Name string                 `json:"name"`
				Args map[string]interface{} `json:"arguments"`
			}
			if json.Unmarshal(r.Params, &p) != nil {
				mal(-32602, "Datos no válidos")
				return
			}
			existe := false
			for _, d := range toolDeclarations() {
				existe = existe || d.Name == p.Name
			}
			if !existe || soloPantalla[p.Name] || (cambian[p.Name] && !admin) {
				mal(-32602, "Herramienta no disponible")
				return
			}
			if p.Args == nil {
				p.Args = map[string]interface{}{}
			}
			res := asToolResultMap(newToolExecutor(db, cfg).execute(p.Name, p.Args).Result)
			if cambian[p.Name] {
				serviceslayer.LogAuditWithEmail(db, "REQUEST", "mcp", "Pedido por MCP: "+p.Name,
					models.JSON{"herramienta": p.Name}, middleware.GetClientIP(c), middleware.GetActorEmail(c))
			}
			if _, espera := res["pregunta"]; espera {
				// El código de aprobar nunca sale por aquí
				res = map[string]interface{}{"success": true, "pendiente": true,
					"message": "Preparado, todavía no hecho. Una persona debe aprobarlo en RNV Manager en los próximos 30 minutos, escribiendo «por aprobar» en el asistente."}
			}
			b, _ := json.Marshal(res)
			falla, _ := res["success"].(bool)
			bien(gin.H{"content": []gin.H{{"type": "text", "text": string(b)}}, "isError": !falla})
		default:
			mal(-32601, "Método no disponible")
		}
	}
}
