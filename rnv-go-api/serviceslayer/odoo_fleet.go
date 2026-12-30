package serviceslayer

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/renace/rnv-go-api/config"
	"github.com/renace/rnv-go-api/models"
	"gorm.io/gorm"
)

// Programa que corre en cada servidor sin dejar nada instalado. Solo lee. Es el mismo del MCP «renace-odoo».
//
//go:embed odoo_remoto.py
var odooRemote string

// Servidores que rechazaron la clave: insistir haría que bloqueen a RNV, así que se vuelve a probar al día siguiente.
var (
	deniedMu sync.Mutex
	denied   = map[string]time.Time{}
)

const deniedMsg = "la clave que RNV tiene guardada para este servidor ya no sirve"

// FleetResult es lo que contestó un servidor.
type FleetResult struct {
	Server string          `json:"servidor"`
	IP     string          `json:"ip"`
	Data   json.RawMessage `json:"datos,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// OdooFleet pregunta lo mismo a todos los servidores a la vez, o solo a los que coincidan con `only`.
func OdooFleet(db *gorm.DB, cfg *config.Config, action, only string, args map[string]interface{}) []FleetResult {
	var list []models.VPS
	db.Find(&list)
	only = strings.ToLower(strings.TrimSpace(only))
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		out []FleetResult
	)
	for _, v := range list {
		if only != "" && !strings.Contains(strings.ToLower(v.Name), only) && v.IPAddress != only {
			continue
		}
		wg.Add(1)
		go func(v models.VPS) {
			defer wg.Done()
			r := askOdooServer(v, cfg, action, args)
			mu.Lock()
			out = append(out, r)
			mu.Unlock()
		}(v)
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].Server < out[j].Server })
	return out
}

func askOdooServer(v models.VPS, cfg *config.Config, action string, args map[string]interface{}) FleetResult {
	res := FleetResult{Server: v.Name, IP: v.IPAddress}
	deniedMu.Lock()
	wait := time.Since(denied[v.IPAddress]) < 24*time.Hour
	deniedMu.Unlock()
	if wait {
		res.Error = deniedMsg
		return res
	}
	in := map[string]interface{}{}
	for k, x := range args {
		in[k] = x
	}
	in["accion"], in["tipo"] = action, "servicio"
	raw, _ := json.Marshal(in)
	// Los datos viajan codificados: nada de lo que se pregunta llega a la consola del servidor como texto.
	code := fmt.Sprintf("import json,base64\nA=json.loads(base64.b64decode('%s'))\n%s", base64.StdEncoding.EncodeToString(raw), odooRemote)
	cmd := "echo " + base64.StdEncoding.EncodeToString([]byte(code)) + " | base64 -d | nice python3 -I -"
	r := SSHExec(VPSSSHConfig(v, cfg), cmd, 40)
	i := strings.LastIndex(r.Output, "\x02")
	if i < 0 {
		res.Error = "el servidor no contestó bien"
		if strings.Contains(r.Error, "unable to authenticate") {
			deniedMu.Lock()
			denied[v.IPAddress] = time.Now()
			deniedMu.Unlock()
			res.Error = deniedMsg
		}
		return res
	}
	var ans struct {
		OK    json.RawMessage `json:"ok"`
		Error string          `json:"error"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(r.Output[i+1:])), &ans) != nil {
		res.Error = "respuesta ilegible"
		return res
	}
	res.Data, res.Error = ans.OK, ans.Error
	return res
}
