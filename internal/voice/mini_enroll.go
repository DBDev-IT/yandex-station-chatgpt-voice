package voice

import (
	"encoding/binary"
	"math"
	"os"
	"time"
)

const miniRun = "/tmp/yandex-station-chatgpt-voice/"
const lessonFrames = 120

type miniLesson struct {
	poll int
	data []byte
}

// Only the explicit learning mode accepts a request. Each request expires.
func (d *iiDetector) learn(pcm []int16, pair float64) {
	l := d.lesson
	if l.data == nil {
		l.poll++
		if l.poll%5 != 0 {
			return
		}
		info, err := os.Lstat(miniRun + "ask")
		if err != nil || !info.Mode().IsRegular() || time.Since(info.ModTime()) > 5*time.Second {
			return
		}
		if os.Remove(miniRun+"ask") != nil {
			return
		}
		l.data = make([]byte, 0, lessonFrames*20)
	}
	var energy float64
	for _, v := range pcm {
		energy += float64(v) * float64(v)
	}
	l.data = binary.LittleEndian.AppendUint16(l.data, uint16(math.Sqrt(energy/320)*1.99))
	l.data = binary.LittleEndian.AppendUint16(l.data, uint16(min(65535.0, pair*10000)))
	for _, v := range d.bands(pcm) {
		l.data = append(l.data, byte(math.Round(float64(v)*120)+128))
	}
	if len(l.data) == lessonFrames*20 {
		f, err := os.CreateTemp(miniRun, "bands-")
		if err == nil {
			_, err = f.Write(l.data)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(f.Name(), miniRun+"answer")
			}
			_ = os.Remove(f.Name())
		}
		if err != nil {
			d.report.Print("IIshka training write failed")
		}
		l.data = nil
	}
}
