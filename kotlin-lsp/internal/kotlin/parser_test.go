package kotlin

import (
	"os"
	"testing"
)

func TestParseModern(t *testing.T) {
	src, err := os.ReadFile("../../testdata/modern.kt")
	if err != nil {
		t.Fatal(err)
	}
	f := Parse(string(src), false)
	for _, e := range f.Errors {
		t.Errorf("unexpected error %q at %d: %q", e.Msg, e.Start, string(src[e.Start:min(len(src), e.End+10)]))
	}
	names := map[string]bool{}
	f.Walk(func(d *Decl) bool {
		names[d.Name] = true
		if testing.Verbose() {
			t.Logf("%-16s %-12s %q", d.Kind, d.Name, d.Signature())
		}
		return true
	})
	for _, n := range []string{"Logger", "Shape", "Circle", "Empty", "Handler", "area", "Vm", "city", "RED", "hex",
		"shout", "second", "json", "tpl", "i", "x", "k", "n", "inner", "main", "v", "c", "e", "logger", "it"} {
		if !names[n] {
			t.Errorf("missing decl %s", n)
		}
	}
	if f.Package != "com.example.app" || len(f.Imports) != 3 || f.Imports[2].Name() != "Id" {
		t.Errorf("package/imports wrong: %q %+v", f.Package, f.Imports)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"fun f( { }":           "",
		"class { }":            "Name expected",
		"val x = \"abc":        "Unterminated string literal",
		"fun f() { val y = 1 ": "Missing '}'",
		"fun g(a) {}":          "Parameters must have type annotation",
	}
	for src, want := range cases {
		f := Parse(src, false)
		if len(f.Errors) == 0 {
			t.Errorf("%q: expected errors", src)
			continue
		}
		if want == "" {
			continue
		}
		found := false
		for _, e := range f.Errors {
			if e.Msg == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q: want %q, got %+v", src, want, f.Errors)
		}
	}
}
