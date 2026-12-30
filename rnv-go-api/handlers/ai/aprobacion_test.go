package ai

import (
	"regexp"
	"testing"
)

func TestAprobacion(t *testing.T) {
	n := 0
	r := pedirAprobacion("¿Enviar a Coca?", "texto", func() map[string]interface{} {
		n++
		return map[string]interface{}{"success": true, "message": "ok"}
	})
	q := r["pregunta"].(string)
	bloque := regexp.MustCompile(`(?s):::confirm\n(.*?)\n:::`).FindStringSubmatch(q)[1]
	if n != 0 {
		t.Fatal("envió sin aprobar")
	}
	for _, m := range []string{"si", "Sí, confirmo", "Sí, confirmo: ¿Enviar a Coca?", "Sí, confirmo: x (código 1)"} {
		if _, ok := tryAprobacion(m); ok || n != 0 {
			t.Fatal("aprobó con", m)
		}
	}
	if _, ok := tryAprobacion("Sí, confirmo: " + bloque); !ok || n != 1 {
		t.Fatal("no envió al aprobar")
	}
	tryAprobacion("Sí, confirmo: " + bloque)
	if n != 1 {
		t.Fatal("envió dos veces")
	}
}
