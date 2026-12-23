package voice

/*
#cgo linux LDFLAGS: -ldl
#include <stdlib.h>
#include "station_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

const activationRoot = "/system/vendor/quasar/spotter_models/activation"

func alisaModel(root string) (string, error) {
	for _, name := range []string{"alisa", "alice", "алиса", "Alice", "Alisa"} {
		path := filepath.Join(root, name)
		valid := true
		for _, file := range []string{"flags.txt", "acoustic_model.nnet", "words.txt"} {
			info, err := os.Stat(filepath.Join(path, file))
			if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
				valid = false
				break
			}
		}
		if valid {
			return path, nil
		}
	}
	return "", errors.New("no compatible Alisa activation model")
}

type nativeSpotter struct {
	native    *C.station_spotter
	directory string
	gain int
}

//nolint:nonamedreturns // Deferred failure cleanup needs both the created directory and the final error.
func modelOverlay(stock string) (directory string, result error) {
 return modelOverlayProfile(stock, "stock")
}

func modelOverlayProfile(stock, profile string) (directory string, result error) {
	flags, err := os.ReadFile(filepath.Join(stock, "flags.txt"))
	if err != nil {
		return "", errors.New("cannot read stock Alisa model flags")
	}
	text := wakeFlags(string(flags),profile)
	for _, flag := range []string{"freq-filter-enabled", "use-tts-blocker"} {
		old := flag + " true"
		if !strings.Contains(text, old) && !strings.Contains(text, flag+" false") {
			return "", errors.New("unexpected stock Alisa model flags")
		}
		text = strings.ReplaceAll(text, old, flag+" false")
	}
	directory, err = os.MkdirTemp("", "chatgpt-alisa-*")
	if err != nil {
		return "", errors.New("cannot create private Alisa model overlay")
	}
	defer func() {
		if result != nil {
			result = errors.Join(result, removeModelOverlay(directory))
		}
	}()
	for _, file := range []string{"acoustic_model.nnet", "words.txt", "lda.mat", "tts-timings-info"} {
		if file == "lda.mat" || file == "tts-timings-info" {
			info, statErr := os.Stat(filepath.Join(stock, file))
			if errors.Is(statErr, os.ErrNotExist) {
				continue
			}
			if statErr != nil || (file == "lda.mat" && !info.Mode().IsRegular()) ||
				(file == "tts-timings-info" && !info.IsDir()) {
				return directory, fmt.Errorf("invalid Alisa model resource %s", file)
			}
		}
		if symlinkErr := os.Symlink(filepath.Join(stock, file), filepath.Join(directory, file)); symlinkErr != nil {
			return directory, symlinkErr
		}
	}
	if writeFileErr := os.WriteFile(filepath.Join(directory, "flags.txt"), []byte(text), 0600); writeFileErr != nil {
		return directory, writeFileErr
	}
	return directory, nil
}

func newNativeSpotter() (*nativeSpotter, error) {
	stock, err := alisaModel(activationRoot)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStationAudio, err)
	}
	profile, gain := wakeSensitivity()
	dir, err := modelOverlayProfile(stock,profile)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errStationAudio, err)
	}
	model := C.CString(dir)
	defer C.free(unsafe.Pointer(model))
	var message [512]C.char
	native := C.station_spotter_open(model, &message[0], C.size_t(len(message)))
	if native == nil {
		return nil, fmt.Errorf(
			"%w: %w",
			errStationAudio,
			errors.Join(errors.New(C.GoString(&message[0])), removeModelOverlay(dir)),
		)
	}
	return &nativeSpotter{native: native, directory: dir, gain: gain}, nil
}

func (s *nativeSpotter) feed(pcm []int16) (bool, error) {
	if len(pcm) != captureSamples {
		return false, errors.New("native spotter requires a 20ms capture frame")
	}
	var enhanced [captureSamples]int16
 if s.gain>1 {
  for i,v:=range pcm{
   n:=int(v)*s.gain
   if n>32767{n=32767}
   if n< -32768{n= -32768}
   enhanced[i]=int16(n)
  }
  pcm=enhanced[:]
 }
 var message [512]C.char
 result := C.station_spotter_feed(
		s.native,
		(*C.int16_t)(unsafe.Pointer(&pcm[0])),
		C.size_t(len(pcm)*pcmSampleBytes),
		&message[0],
		C.size_t(len(message)),
	)
	if result < 0 {
		return false, fmt.Errorf("%w: %s", errStationAudio, C.GoString(&message[0]))
	}
	return result == 1, nil
}

func (s *nativeSpotter) close() error {
	if s.native == nil {
		return nil
	}
	var message [512]C.char
	result := C.station_spotter_close(s.native, &message[0], C.size_t(len(message)))
	s.native = nil
	err := removeModelOverlay(s.directory)
	if result != 0 {
		err = errors.Join(fmt.Errorf("%w: %s", errCleanup, C.GoString(&message[0])), err)
	}
	return err
}

func removeModelOverlay(directory string) error {
	if os.RemoveAll(directory) != nil {
		return fmt.Errorf("%w: cannot remove native model overlay", errCleanup)
	}
	return nil
}

// The stock file remains untouched. Moderate is the default, with a
// reversible local override. Only replace known single-model thresholds.
func wakeFlags(text, profile string) string {
 sub, hit:="", ""
 switch profile {
 case "normal":sub,hit="0.20","0.40"
 case "high":sub,hit="0.18","0.36"
 default:return text
 }
 lines:=strings.Split(text,"\n")
 for i,line:=range lines{
  fields:=strings.Fields(line)
  if len(fields)!=2{continue}
  if fields[0]=="thresholds"&&fields[1]=="0.44"{lines[i]="thresholds "+hit}
  if fields[0]=="subthresholds"&&fields[1]=="0.22"{lines[i]="subthresholds "+sub}
 }
 return strings.Join(lines,"\n")
}
func wakeSensitivity()(string,int){
 path:="/data/yandex-station-chatgpt-voice/wake-sensitivity"
 if st,e:=os.Lstat(path);e==nil&&st.Mode().IsRegular()&&st.Size()<=32 {
  if f,e:=os.Open(path);e==nil{
   b,e:=io.ReadAll(io.LimitReader(f,33));f.Close()
   if e==nil{switch strings.TrimSpace(string(b)){
    case "stock":return "stock",1
    case "high":return "high",3
    case "normal":return "normal",2
   }}
  }
 }
 return "normal",2
}
