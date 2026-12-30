package scheduler

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"github.com/renace/rnv-go-api/serviceslayer"
	"gorm.io/gorm"
)

var diskRe = regexp.MustCompile(`^(\d+)% del disco`)

// StartOdooWatch mira cada 10 minutos que los Odoo respondan y que quede disco. Avisa a la segunda falla seguida.
func StartOdooWatch(db *gorm.DB, cfg *config.Config) {
	log.Println("[Odoo] vigilancia iniciada (cada 10 min)")
	fails, told := map[string]int{}, map[string]time.Time{}
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		watchOdoo(db, cfg, fails, told)
		<-t.C
	}
}

func watchOdoo(db *gorm.DB, cfg *config.Config, fails map[string]int, told map[string]time.Time) {
	seen, blind := 0, 0
	var bad, good []string
	for _, r := range serviceslayer.OdooFleet(db, cfg, "salud", "", nil) {
		var d struct {
			Instancias map[string]string `json:"instancias"`
			Equipo     string            `json:"equipo"`
		}
		if r.Error != "" || json.Unmarshal(r.Data, &d) != nil {
			blind++
			continue
		}
		for name, state := range d.Instancias {
			seen++
			key := r.IP + "/" + name
			if strings.HasSuffix(state, "no responde") {
				fails[key]++
				if fails[key] == 2 {
					bad = append(bad, fmt.Sprintf("El Odoo de %s no responde (servidor %s)", name, r.Server))
					told[key] = time.Now()
				}
				continue
			}
			if !told[key].IsZero() {
				good = append(good, fmt.Sprintf("El Odoo de %s volvió a responder", name))
				delete(told, key)
			}
			fails[key] = 0
		}
		if m := diskRe.FindStringSubmatch(d.Equipo); m != nil {
			used, _ := strconv.Atoi(m[1])
			key := r.IP + "/disco"
			if used >= 90 && time.Since(told[key]) > 24*time.Hour {
				told[key] = time.Now()
				bad = append(bad, fmt.Sprintf("Al servidor %s le queda poco disco: %d%% usado", r.Server, used))
			}
		}
	}
	log.Printf("[Odoo] revisados=%d sin_entrada=%d avisos=%d", seen, blind, len(bad)+len(good))
	tellOdoo(db, cfg, "alert", "Atención en los Odoo", bad)
	tellOdoo(db, cfg, "success", "Odoo recuperado", good)
}

func tellOdoo(db *gorm.DB, cfg *config.Config, kind, title string, lines []string) {
	if len(lines) == 0 {
		return
	}
	items := ""
	for _, l := range lines {
		serviceslayer.CreateNotification(db, kind, title, l, models.JSON{"type": "odoo"})
		items += "<li style=\"margin:8px 0\">" + html.EscapeString(l) + "</li>"
	}
	if cfg == nil || cfg.NotificationEmail == "" {
		return
	}
	_ = serviceslayer.SendEmail(db, cfg, cfg.NotificationEmail, "RNV — "+title, `<div style="font-family:sans-serif;max-width:560px;padding:20px;color:#0c1222"><h2>`+title+`</h2><ul style="padding-left:18px">`+items+`</ul></div>`)
}
