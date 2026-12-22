package voice

import (
	"encoding/binary"
	"io"
	"os"
)

const cueRoot = "/data/yandex-station-chatgpt-voice/"
const maxCustomCueBytes = playbackSampleRate * stereoFrameBytes * 2

func cuePath(f cueFrequency) string {
	switch f {
	case readyCueFrequency:
		return cueRoot + "connect.pcm"
	case endCueFrequency:
		return cueRoot + "disconnect.pcm"
	default:
		return ""
	}
}

func customCueExists(f cueFrequency) bool {
	return validCueFile(cuePath(f))
}

func validCueFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 &&
		info.Size() <= maxCustomCueBytes && info.Size()%stereoFrameBytes == 0
}

// Local, headerless S16_LE, 48 kHz stereo. No recording or network access.
func readStationCue(path string) []byte {
	if !validCueFile(path) {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxCustomCueBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxCustomCueBytes || len(data)%stereoFrameBytes != 0 {
		return nil
	}
	return data
}

func stationCueData(f cueFrequency) []byte {
	if data := readStationCue(cuePath(f)); data != nil {
		return data
	}
	pcm := cuePCM(f)
	data := make([]byte, len(pcm)*pcmSampleBytes)
	for i, sample := range pcm {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(sample))
	}
	return data
}

func earlyCueEnabled() bool {
	info, err := os.Lstat(cueRoot + "cue-on-wake")
	return err == nil && info.Mode().IsRegular()
}
