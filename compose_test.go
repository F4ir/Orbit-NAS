package main

import (
	"strings"
	"testing"
)

func TestFillCompose(t *testing.T) {
	tpl := "services:\n  x:\n    ports:\n      - \"${PORT}:80\"\n    environment:\n      - PASS=${PASS}\n      - A=${A}\n    volumes:\n      - ${DIR}:/data\n    command: run ${A}"
	out := fillCompose(tpl, map[string]string{"PORT": "8080", "PASS": `a$b"c'd #e: f\g<h>`, "A": "plain", "DIR": "/mnt/tank/my files"})
	for _, w := range []string{`- "8080:80"`, `- "PASS=a$$b\"c'd #e: f\\g<h>"`, "- A=plain", "- /mnt/tank/my files:/data", "command: run plain"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %s in\n%s", w, out)
		}
	}
}
