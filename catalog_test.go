package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Renders every app template like an install does and checks nothing is left unfilled.
func TestCatalogTemplates(t *testing.T) {
	out := os.Getenv("COMPOSE_OUT")
	seen := map[string]bool{}
	for _, tpl := range catalog {
		if seen[tpl.ID] {
			t.Errorf("duplicate id %s", tpl.ID)
		}
		seen[tpl.ID] = true
		vars := map[string]string{"PUID": "65534", "PGID": "100", "TZ": "UTC", "APPDATA": "/mnt/tank/apps/x/data", "NAME": tpl.ID, "DRI": "", "HOSTIP": "192.168.1.2"}
		for _, v := range tpl.Vars {
			val := v.Default
			if val == "" {
				val = map[string]string{"path": "/mnt/tank/x", "port": "1234"}[v.Type]
			}
			if val == "" {
				val = "abc12345"
			}
			vars[v.Key] = val
		}
		c := tpl.Compose
		for k, v := range vars {
			c = strings.ReplaceAll(c, "${"+k+"}", v)
		}
		if strings.Contains(c, "${") {
			t.Errorf("%s: unfilled variable in compose", tpl.ID)
		}
		if tpl.WebVar != "" && !strings.Contains(tpl.Compose, "${"+tpl.WebVar+"}") && !strings.Contains(tpl.Compose, "network_mode: host") {
			t.Errorf("%s: web port var not used", tpl.ID)
		}
		if out != "" {
			os.MkdirAll(out, 0755)
			os.WriteFile(filepath.Join(out, tpl.ID+".yml"), []byte(c), 0644)
		}
	}
	t.Logf("%d apps", len(catalog))
}
