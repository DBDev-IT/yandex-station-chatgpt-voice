package voice

import (
	"bytes"
	"os"
	"testing"
)

func TestLocalCueBounds(t *testing.T) {
	path := t.TempDir() + "/test.pcm"
	for _, size := range []int{0, 3, 4, 19200, maxCustomCueBytes, maxCustomCueBytes + 4} {
		src := bytes.Repeat([]byte{1}, size)
		if err := os.WriteFile(path, src, 0600); err != nil {
			t.Fatal(err)
		}
		got := readStationCue(path)
		want := size > 0 && size%4 == 0 && size <= maxCustomCueBytes
		if (got != nil) != want || (want && !bytes.Equal(src, got)) {
			t.Fatalf("unexpected cue read for length %d", size)
		}
	}
	if cuePath(failureCueFrequency) != "" || cuePath(readyCueFrequency) == cuePath(endCueFrequency) {
		t.Fatal("cue paths overlap")
	}
}
