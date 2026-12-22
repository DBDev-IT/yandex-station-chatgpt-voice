package voice

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

const miniLightRoot = "/sys/class/leds"
const miniLightApp = "/data/yandex-station-chatgpt-voice/"

type miniLamp struct {
	path string
	base int
	last int
	max  int
}

func miniRead(path string) (int, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(b)))
}

func miniSnapshot(root string, names []string, ring bool) ([]miniLamp, error) {
	group := make([]miniLamp, len(names))
	for i, name := range names {
		dir := root + "/mini2:" + name + "/"
		trigger, err := os.ReadFile(dir + "trigger")
		if err != nil || !strings.Contains(string(trigger), "[none]") {
			return nil, fmt.Errorf("trigger unavailable or active on %s", name)
		}
		top, err := miniRead(dir + "max_brightness")
		if err != nil || top <= 0 {
			return nil, fmt.Errorf("invalid brightness range on %s", name)
		}
		path := dir + "brightness"
		v, err := miniRead(path)
		if err != nil || v < 0 || v > top || (ring && v != 0) {
			return nil, fmt.Errorf("busy or unreadable %s", name)
		}
		group[i] = miniLamp{path, v, v, top}
	}
	return group, nil
}

// Yield on external changes. Never overwrite another writer's new value on exit.
func (l *miniLamp) set(v int) bool {
	v = min(l.max, max(0, v))
	if v == l.last {
		return true
	}
	got, err := miniRead(l.path)
	if err != nil || got != l.last {
		return false
	}
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return false
	}
	_, err = f.WriteString(strconv.Itoa(v) + "\n")
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return false
	}
	l.last = v
	return true
}

func miniRestore(group []miniLamp) {
	for i := range group {
		group[i].set(group[i].base)
	}
}

func miniEnabled(name string) bool {
	info, err := os.Lstat(miniLightApp + name)
	return err == nil && info.Mode().IsRegular()
}

func miniRingNames() []string {
	var names []string
	for _, color := range []string{"blue", "green", "red"} {
		for n := 1; n <= 6; n++ {
			names = append(names, fmt.Sprintf("%s:ring%d", color, n))
		}
	}
	return names
}

func miniClockNames() []string {
	var names []string
	for n := 1; n <= 4; n++ {
		for _, ch := range "ABCDEFG" {
			names = append(names, fmt.Sprintf("white:clock%c%d", ch, n))
		}
	}
	return names
}

type miniFrame struct {
	ring  [12]int
	clock [28]int
}

func miniPattern(t float64, ready bool, level float64) miniFrame {
	var f miniFrame
	for i := 0; i < 6; i++ {
		phase := 2 * math.Pi * (t/1.35 - float64(i)/6)
		light := 9 + 156*math.Pow((1+math.Cos(phase))/2, 4)
		if ready {
			light = 36 + 18*math.Sin(2*math.Pi*t/3) + 134*level
		}
		f.ring[i] = int(light)
		f.ring[i+6] = int(light * (0.39 + 0.32*level))
		if ready {
			f.ring[i] = int(light * 0.80)
			f.ring[i+6] = int(light)
		}
	}
	for d := 0; d < 4; d++ {
		base := d * 7
		switch {
		case !ready:
			pos := (int(t*8) + d) % 6
			f.clock[base+pos] = 62
			f.clock[base+(pos+5)%6] = 17
		case level < 0.05:
			f.clock[base+6] = 24 + int(11*math.Sin(2*math.Pi*t/3-float64(d)*0.6))
		default:
			// Mirrored volume bars, not a frequency spectrum.
			h := level
			if d == 0 || d == 3 {
				h *= 0.66
			}
			for row, segment := range []int{3, 6, 0} {
				f.clock[base+segment] = int(72 * min(1.0, max(0.0, 3.6*h-float64(row))))
			}
		}
	}
	return f
}

func startMiniLights(e *stationEpoch, gate *stationGate) func(error) {
	ringOn, clockOn := miniEnabled("voice-ring"), miniEnabled("voice-clock")
	if !ringOn && !clockOn {
		return func(error) {}
	}
	end := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runMiniLights(e, gate, ringOn, clockOn, end)
	}()
	return func(err error) {
		end <- err
		<-done
	}
}

func runMiniLights(e *stationEpoch, gate *stationGate, ringOn, clockOn bool, end <-chan error) {
	var ring, clock, symbols []miniLamp
	hideSymbols := !miniEnabled("voice-keep-symbols")
	defer func() { miniRestore(symbols) }()
	defer func() {
		miniRestore(ring)
		miniRestore(clock)
	}()
	idle := func() bool {
		gate.mu.Lock()
		defer gate.mu.Unlock()
		return gate.current == e && gate.state == aliceIdle && gate.number == e.number
	}
	if !idle() {
		return
	}
	if ringOn {
		var err error
		ring, err = miniSnapshot(miniLightRoot, miniRingNames(), true)
		if err != nil {
			e.report.Print("Voice ring skipped: ", err)
		}
	}
	started := time.Now()
	var ending time.Time
	var failed bool
	var level float64
	var tick int
	ticker := time.NewTicker(time.Second / 30)
	defer ticker.Stop()
	for {
		select {
		case err := <-end:
			if errors.Is(err, errAlicePriority) || errors.Is(err, context.Canceled) || !idle() {
				return
			}
			ending, failed = time.Now(), err != nil
			miniRestore(ring)
			ring = nil
			miniRestore(symbols)
			symbols = nil
		case <-ticker.C:
		}
		if !idle() || (len(ring) == 0 && !clockOn) {
			return
		}
		if ending.IsZero() && !e.allowed() {
			return
		}
		now := time.Now()
		t := now.Sub(started).Seconds()
		peak := e.output.lightPeak.Swap(0)
		level = max(level*0.74, min(1.0, max(0.0, (float64(peak)-200)/15000)))
		ready := e.output.lightReady.Load()
		f := miniPattern(t, ready, level)
		scale := min(1.0, t*6)
		if !ending.IsZero() {
			x := now.Sub(ending).Seconds() / 0.5
			if x >= 1 {
				return
			}
			scale = 1 - x
			if failed {
				scale = math.Pow(math.Sin(2*math.Pi*x), 2)
			}
		}
		// Red is reserved for the native system. Stop if it lights up.
		if len(ring) != 0 {
			for i := 12; i < 18; i++ {
				if v, err := miniRead(ring[i].path); err != nil || v != 0 {
					return
				}
			}
			for i, v := range f.ring {
				if !idle() {
					return
				}
				if !ring[i].set(int(float64(v) * scale)) {
					miniRestore(ring)
					ring = nil
					e.report.Print("Voice ring released: external change or I/O error.")
					break
				}
			}
		}
		tick++
		if !clockOn || tick%3 != 1 {
			continue
		}
		// Leave time for the native clock to redraw around minute changes.
		if now.Second() == 59 || now.Second() == 0 {
			miniRestore(clock)
			miniRestore(symbols)
			clock, symbols = nil, nil
			continue
		}
		if clock == nil {
			var err error
			clock, err = miniSnapshot(miniLightRoot, miniClockNames(), false)
			if err != nil {
				e.report.Print("Voice clock skipped: ", err)
				clockOn = false
				continue
			}
			visible := false
			for _, l := range clock {
				visible = visible || l.base > 0
			}
			if !visible {
				e.report.Print("Voice clock skipped: display off.")
				clockOn = false
				continue
			}
			e.report.Print("Voice clock animation active.")
		}
		// This display exposes auxiliary segments without a named colon.
		// Suppress lit symbols only while animating the active voice display.
		if ready && hideSymbols && symbols == nil && ending.IsZero() {
			names := []string{"white:clockPLUS1", "white:clockPLUS2", "white:clockPLUS3", "white:clockPLUS4", "white:clockMINUS", "white:clockDEGREE"}
			symbols = make([]miniLamp, 0, len(names))
			for _, name := range names {
				if !idle() {
					return
				}
				part, err := miniSnapshot(miniLightRoot, []string{name}, false)
				if err == nil && part[0].base > 0 && idle() && part[0].set(0) {
					symbols = append(symbols, part[0])
					e.report.Print("Voice clock hidden: ", name)
				}
			}
		}
		for i, v := range f.clock {
			if !idle() {
				return
			}
			if !clock[i].set(int(float64(v) * scale)) {
				miniRestore(clock)
				miniRestore(symbols)
				symbols = nil
				clock, clockOn = nil, false
				e.report.Print("Voice clock released: external change or I/O error.")
				break
			}
		}
	}
}
