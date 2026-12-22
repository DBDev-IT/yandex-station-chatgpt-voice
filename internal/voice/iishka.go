package voice

/*
#cgo linux LDFLAGS: -lm
#include <stdlib.h>
#include <stdint.h>
void *ii_open(const uint8_t *, size_t);
void ii_train(void *, const int16_t *, float *);
float ii_feed(void *, const int16_t *);
*/
import "C"

import (
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"unsafe"
)

const iiRoot = "/data/yandex-station-chatgpt-voice/"

type iiDetector struct {
	stock  *nativeSpotter
	custom unsafe.Pointer
	report *log.Logger
	mode   string
	limit  float64
	prior  float64
	best   float64
	frames int
	cool   int
	lesson *miniLesson
}

func openIIDetector(report *log.Logger) (*iiDetector, error) {
	d := &iiDetector{report: report}
	raw, _ := os.ReadFile(iiRoot + "iishka.mode")
	mode := strings.TrimSpace(string(raw))
	if mode == "test" || mode == "only" || mode == "both" || mode == "learn" {
		model, err := os.ReadFile(iiRoot + "iishka.bin")
		if personal, readErr := os.ReadFile(iiRoot + "iishka.personal"); readErr == nil && len(personal) == 7694 && string(personal[:4]) == "II01" {
			model, err = personal, nil
		}
		if err == nil && len(model) == 7694 {
			d.custom = C.ii_open((*C.uint8_t)(unsafe.Pointer(&model[0])), C.size_t(len(model)))
		}
		if d.custom != nil {
			d.mode = mode
			if mode == "learn" {
				d.lesson = &miniLesson{}
			}
			d.limit, d.prior, d.best = 0.310, 10, 10
			if mode == "test" {
				d.limit = 0.325
			}
			if b, err := os.ReadFile(iiRoot + "iishka.threshold"); err == nil {
				if n, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && n >= 0.20 && n <= 0.36 {
					d.limit = n
				}
			}
			report.Printf("IIshka mode=%s threshold=%.3f", mode, d.limit)
		} else {
			if mode == "learn" {
				return nil, errors.New("IIshka training requires valid templates")
			}
			report.Print("IIshka: invalid templates, using Yandex.")
		}
	}
	if d.mode != "only" && d.mode != "learn" {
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
		pair := max(d.prior, score)
		d.prior = score
		if d.lesson != nil {
			d.learn(pcm, pair)
			return false, nil
		}
		if d.mode == "test" && d.frames < 3000 {
			d.frames++
			d.best = min(d.best, pair)
			if d.frames%100 == 0 {
				d.report.Printf("IIshka probe best2=%.3f", d.best)
				d.best = 10
			}
		}
		if d.cool > 0 {
			d.cool--
		} else if pair < d.limit {
			d.cool = 40
			if d.mode != "test" {
				d.report.Printf("IIshka wake match: distance=%.3f", pair)
				return true, nil
			}
			d.report.Printf("IIshka test match: distance=%.3f", pair)
		}
	}
	if d.stock != nil {
		return d.stock.feed(pcm)
	}
	return false, nil
}

func (d *iiDetector) bands(pcm []int16) [16]float32 {
	var bands [16]float32
	C.ii_train(d.custom, (*C.int16_t)(unsafe.Pointer(&pcm[0])), (*C.float)(unsafe.Pointer(&bands[0])))
	return bands
}
