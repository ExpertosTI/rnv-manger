package whatsapp

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/renace/rnv-go-api/config"
)

func TestEntranteSoloAutorizados(t *testing.T) {
	k := strings.Repeat("k", 32)
	t.Setenv("RNV_ENTRADA_CLAVE", k)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/e", Entrante(nil, &config.Config{WhatsAppOwnerNumber: "18494577463"}))
	for _, x := range []struct {
		clave, numero string
		quiere        int
	}{{"", "18494577463", 401}, {"mala", "18494577463", 401}, {k, "18095550000", 403}, {k, "", 403}} {
		q := httptest.NewRequest("POST", "/e", strings.NewReader(`{"numero":"`+x.numero+`","texto":"hola"}`))
		q.Header.Set("X-RNV-Clave", x.clave)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, q)
		if w.Code != x.quiere {
			t.Fatalf("%+v dio %d", x, w.Code)
		}
	}
}
