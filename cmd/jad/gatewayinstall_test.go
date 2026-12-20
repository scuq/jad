package main

import (
	"strings"
	"testing"
)

func TestGatewayUnitsNameTheBinary(t *testing.T) {
	for _, u := range []string{gatewayUnit, loginServiceUnit} {
		got := strings.ReplaceAll(u, "BIN", packageBin)
		if !strings.Contains(got, "ExecStart="+packageBin+" ") || strings.Contains(got, "BIN") {
			t.Errorf("unit:\n%s", got)
		}
	}
}
