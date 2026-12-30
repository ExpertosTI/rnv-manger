package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/models"
	"gorm.io/gorm"
)

// Un colaborador solo toca lo de sus clientes. Todo lo que no esté en esta lista le queda cerrado,
// así una ruta nueva nace protegida. Cada una de estas filtra por sus propios clientes.
var deColaborador = map[string]bool{
	"GET /api/auth/me": true, "POST /api/auth/logout": true, "POST /api/health": true,
	"GET /api/clients": true, "POST /api/clients": true, "GET /api/clients/:id": true, "PUT /api/clients/:id": true, "DELETE /api/clients/:id": true,
	"POST /api/clients/:id/abonos": true, "PUT /api/clients/:id/stage": true, "GET /api/clients/:id/charges": true, "POST /api/clients/:id/charges": true,
	"GET /api/charges/:id": true, "PUT /api/charges/:id": true, "DELETE /api/charges/:id": true,
	"GET /api/services": true, "GET /api/services/:id": true,
	"GET /api/billing": true, "GET /api/billing/overdue": true, "POST /api/billing": true,
	"GET /api/calendar": true, "GET /api/calendar/export/ics": true, "GET /api/calendar/tasks": true, "POST /api/calendar/tasks": true,
	"PUT /api/calendar/tasks/:id": true, "POST /api/calendar/tasks/:id/postpone": true, "DELETE /api/calendar/tasks/:id": true,
	"GET /api/notifications": true, "PUT /api/notifications": true,
}

// Un token de consulta lee, pero no estas partes.
var cerradoConsulta = []string{"/api/vault", "/api/users", "/api/settings", "/api/ssh", "/api/backup", "/api/whatsapp", "/api/auth/service-tokens", "/api/email"}

// Permisos va después de RequireAuth y decide por el papel de la persona.
func Permisos(db *gorm.DB) gin.HandlerFunc {
	no := func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "error": "No tiene permiso para esto"})
	}
	return func(c *gin.Context) {
		ruta := c.Request.Method + " " + c.FullPath()
		switch c.GetString("userRole") {
		case "superadmin", "admin":
			c.Next()
		case "affiliate", "collaborator":
			if !deColaborador[ruta] {
				no(c)
				return
			}
			var u models.User
			q := db.Where("is_active = true")
			if id := c.GetString("userID"); id != "" {
				q = q.Where("id = ?", id)
			} else {
				q = q.Where("email = ?", c.GetString("email"))
			}
			if q.First(&u).Error != nil {
				no(c)
				return
			}
			c.Set("colaborador", u.ID)
			c.Next()
		default:
			if ruta == "POST /api/mcp" || ruta == "POST /api/auth/logout" {
				c.Next()
				return
			}
			for _, p := range cerradoConsulta {
				if strings.HasPrefix(c.FullPath(), p) {
					no(c)
					return
				}
			}
			if c.Request.Method != http.MethodGet {
				no(c)
				return
			}
			c.Next()
		}
	}
}

// Colaborador devuelve quién es si la sesión es de un colaborador; vacío si puede verlo todo.
func Colaborador(c *gin.Context) string { return c.GetString("colaborador") }

// SusClientes es la parte de la consulta que deja solo los clientes de ese colaborador.
func SusClientes(db *gorm.DB, id string) *gorm.DB {
	return db.Model(&models.Client{}).Select("id").Where("affiliate_id = ?", id)
}

// EsSuCliente dice si ese cliente es del colaborador.
func EsSuCliente(db *gorm.DB, id, cliente string) bool {
	var n int64
	db.Model(&models.Client{}).Where("id = ? AND affiliate_id = ?", cliente, id).Count(&n)
	return n == 1
}
