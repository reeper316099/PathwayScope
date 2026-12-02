package jsonq

import "testing"

// TestOptionalChainingBehaviour checks that missing keys, wrong types and out-of-range indexes give absent values, never panics.
func TestOptionalChainingBehaviour(t *testing.T) {
	v, ok := Parse([]byte(`{"a":{"b":[1,"x",null,true,2.5]},"n":null,"s":"text","z":0,"e":""}`))
	if !ok {
		t.Fatal("parse")
	}
	b := v.Get("a").Get("b")
	if n, ok := b.Idx(0).Int(); !ok || n != 1 {
		t.Error("Int")
	}
	if _, ok := b.Idx(4).Int(); ok {
		t.Error("2.5 is not an integer")
	}
	if s, ok := b.Idx(1).Str(); !ok || s != "x" {
		t.Error("Str")
	}
	if !b.Idx(2).IsNull() || !b.Idx(2).Present() || b.Idx(9).Present() || v.Get("missing").Present() || v.Get("s").Get("x").Present() || v.Idx(0).Present() {
		t.Error("absent versus null")
	}
	if !b.Idx(3).IsTrue() || b.Idx(0).IsTrue() {
		t.Error("IsTrue")
	}
	for key, want := range map[string]bool{"a": true, "n": false, "s": true, "z": false, "e": false, "missing": false} {
		if v.Get(key).Truthy() != want {
			t.Errorf("Truthy(%s) should be %v", key, want)
		}
	}
	if v.Get("missing").Template() != "undefined" || v.Get("n").Template() != "null" || b.Idx(0).Template() != "1" {
		t.Error("Template")
	}
	if len(b.Arr()) != 5 || v.Get("s").Arr() != nil || !b.IsArray() || v.Get("s").IsArray() {
		t.Error("Arr")
	}
	if v.Get("s").Number() == v.Get("s").Number() || b.Idx(0).Number() != 1 {
		t.Error("Number: text that is not numeric is NaN")
	}
	if v.Get("missing").OrNull() != nil || v.Get("s").StrOr("d") != "text" || v.Get("z").StrOr("d") != "d" {
		t.Error("OrNull / StrOr")
	}
	if _, ok := Parse([]byte(`{bad`)); ok {
		t.Error("bad JSON must not parse")
	}
}
