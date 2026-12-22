package voice

/*
#cgo linux LDFLAGS: -lm
#include <stdlib.h>
#include <stdint.h>
void *ii_open(const uint8_t *, size_t);
float ii_feed(void *, const int16_t *);
*/
import "C"

import (
	"errors"
	"log"
	"os"
	"strings"
	"unsafe"
)

const iiRoot = "/data/yandex-station-chatgpt-voice/"

type iiDetector struct {
	stock  *nativeSpotter
	custom unsafe.Pointer
	report *log.Logger
	mode   string
	hits   int
	cool   int
}

func openIIDetector(report *log.Logger) (*iiDetector, error) {
	d := &iiDetector{report: report}
	raw, _ := os.ReadFile(iiRoot + "iishka.mode")
	mode := strings.TrimSpace(string(raw))
	if mode == "test" || mode == "only" {
		model, err := os.ReadFile(iiRoot + "iishka.bin")
		if err == nil && len(model) == 7694 {
			d.custom = C.ii_open((*C.uint8_t)(unsafe.Pointer(&model[0])), C.size_t(len(model)))
		}
		if d.custom != nil {
			d.mode = mode
		} else {
			report.Print("IIshka: invalid templates, using Yandex.")
		}
	}
	if d.mode != "only" {
		stock, err := newNativeSpotter()
		if err != nil {
			_ = d.close()
			return nil, err
		}
		d.stock = stock
	}
	return d, nil
}

func (d *iiDetector) close() error {
	if d.custom != nil {
		C.free(d.custom)
		d.custom = nil
	}
	if d.stock != nil {
		return d.stock.close()
	}
	return nil
}

func (d *iiDetector) feed(pcm []int16) (bool, error) {
	if len(pcm) != 320 {
		return false, errors.New("IIshka needs a 20 ms frame")
	}
	if d.custom != nil {
		score := float64(C.ii_feed(d.custom, (*C.int16_t)(unsafe.Pointer(&pcm[0]))))
		switch {
		case d.cool > 0:
			d.cool--
		case score < 0.272:
			d.hits++
			if d.hits >= 2 {
				d.hits, d.cool = 0, 65
				if d.mode == "only" {
					return true, nil
				}
				d.report.Printf("IIshka test match: distance=%.3f", score)
			}
		default:
			d.hits = 0
		}
	}
	if d.stock != nil {
		return d.stock.feed(pcm)
	}
	return false, nil
}
