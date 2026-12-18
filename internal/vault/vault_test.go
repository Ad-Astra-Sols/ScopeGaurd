package vault

import "testing"

func TestBox(t *testing.T) {
	if _, e := New(nil); e == nil {
		t.Fatal("empty key")
	}
	box, e := New(make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	b := box.Seal(nil, nil, []byte("secret"), nil)
	if v, e := box.Open(nil, nil, b, nil); e != nil || string(v) != "secret" {
		t.Fatal("round trip")
	}
	b[len(b)-1] ^= 1
	if _, e := box.Open(nil, nil, b, nil); e == nil {
		t.Fatal("tampered")
	}
}
