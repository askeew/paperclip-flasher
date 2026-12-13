package main

import "testing"

func TestBounds(t *testing.T) {

	for _, v := range []Tuning{{430, 495, 100, "fixed"}, {430, 745, 79, "fixed"}, {430, 850, 100, "fixed"}, {430, 741, 100, "fixed"}, {430, 745, 100, "bad"}} {
		if v.Validate() == nil {
			t.Fatalf("accepted unsafe settings %#v", v)
		}
	}
	if (Tuning{430, 725, 85, "curve"}).Validate() != nil {
		t.Fatal("valid settings rejected")
	}
}
func TestCurve(t *testing.T) {
	v := Tuning{430, 740, 80, "curve"}
	for _, c := range []struct {
		temp float64
		want int
	}{{30, 80}, {60, 80}, {70, 90}, {80, 100}, {90, 100}} {
		if v.FanAt(c.temp) != c.want {
			t.Fatal(c)
		}
	}
}
func TestVoltageBounds(t *testing.T) {
	base := Tuning{430, 740, 100, "fixed"}
	for _, mv := range []int{0, 395, 401, 426, 435, 450} {
		v := base
		v.Millivolts = mv
		if v.Validate() == nil {
			t.Fatalf("unsafe voltage step accepted: %d", mv)
		}
	}
	v := base
	v.Millivolts = 425
	if e := v.Validate(); e != nil {
		t.Fatal(e)
	}
	if v.Powerplan() != "740 MHz 0.425 V 100 RPM 100 RPM" {
		t.Fatal(v.Powerplan())
	}
}
