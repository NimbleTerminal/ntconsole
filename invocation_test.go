// Copyright (c) 2026 Neomantra Corp.

package ntconsole

import (
	"reflect"
	"strings"
	"testing"
)

func TestInvocationHelpers(t *testing.T) {
	inv := Invocation{Args: []string{"1.5", "x", "7", "zoom=3", "name=a=b", "=odd", "plain"}}

	if inv.Arg(1) != "x" || inv.Arg(99) != "" || inv.Arg(-1) != "" {
		t.Error("Arg")
	}
	if f, err := inv.Float(0); err != nil || f != 1.5 {
		t.Errorf("Float(0) = %v, %v", f, err)
	}
	if v, err := inv.Int(2); err != nil || v != 7 {
		t.Errorf("Int(2) = %v, %v", v, err)
	}
	if _, err := inv.Float(1); err == nil || !strings.Contains(err.Error(), "argument 1") {
		t.Errorf("Float(1): %v", err)
	}
	if _, err := inv.Int(0); err == nil || !strings.Contains(err.Error(), "argument 0") {
		t.Errorf("Int(0): %v", err)
	}
	if _, err := inv.Int(42); err == nil || !strings.Contains(err.Error(), "argument 42") {
		t.Errorf("Int(42): %v", err)
	}

	kv, rest := inv.KV()
	if want := map[string]string{"zoom": "3", "name": "a=b"}; !reflect.DeepEqual(kv, want) {
		t.Errorf("kv = %v", kv)
	}
	if want := []string{"1.5", "x", "7", "=odd", "plain"}; !reflect.DeepEqual(rest, want) {
		t.Errorf("rest = %q", rest)
	}
	if kv, rest := (Invocation{}).KV(); kv == nil || len(kv) != 0 || rest != nil {
		t.Errorf("empty KV = %v, %v", kv, rest)
	}
}
