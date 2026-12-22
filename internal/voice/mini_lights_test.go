package voice

import (
	"os"
	"testing"
)

func TestMiniRestoreOwnership(t *testing.T) {
	path := t.TempDir() + "/brightness"
	if err := os.WriteFile(path, []byte("80\n"), 0600); err != nil {
		t.Fatal(err)
	}
	g := []miniLamp{{path, 80, 80, 255}}
	if !g[0].set(17) {
		t.Fatal("write failed")
	}
	miniRestore(g)
	if n, err := miniRead(path); err != nil || n != 80 {
		t.Fatal("did not restore")
	}
	if !g[0].set(10) {
		t.Fatal("second write failed")
	}
	if err := os.WriteFile(path, []byte("73\n"), 0600); err != nil {
		t.Fatal(err)
	}
	miniRestore(g)
	if n, err := miniRead(path); err != nil || n != 73 {
		t.Fatal("overwrote a native change")
	}
}

func TestMiniFrames(t *testing.T) {
	if len(miniClockNames()) != 28 || len(miniRingNames()) != 18 {
		t.Fatal("unexpected Mini 2 layout")
	}
	for i := 0; i < 6; i++ {
		f := miniPattern(1.35*float64(i)/6, false, 0)
		if f.ring[i+6] < 160 || f.ring[i] != 132 || f.ring[(i+3)%6+6] > 12 {
			t.Fatal("wrong rotation")
		}
	}
	wait := miniPattern(0, true, 0)
	speech := miniPattern(0, true, 1)
	for i := 0; i < 6; i++ {
		if speech.ring[i] != 136 || speech.ring[i+6] != 170 || wait.ring[i] >= wait.ring[i+6] {
			t.Fatal("unexpected mint color")
		}
	}
	if wait.clock[6] == 0 || wait.clock[3] != 0 || speech.clock[7] == 0 || speech.clock[10] == 0 {
		t.Fatal("unexpected segments")
	}
}
