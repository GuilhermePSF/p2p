package gui

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"

	"github.com/GuilhermePSF/p2p/internal/logger"
	"github.com/hajimehoshi/ebiten/v2/audio"
)

const audioSampleRate = 44100

type sfxKind int

const (
	sfxClick sfxKind = iota
	sfxStart
	sfxConnect
	sfxFail
	sfxCopy
)

type soundBank struct {
	ctx     *audio.Context
	players map[sfxKind]*audio.Player
	muted   bool
	log     *logger.Logger
}

func newSoundBank(log *logger.Logger) *soundBank {
	samples := map[sfxKind][]byte{
		sfxClick:   synthToneSequence([]toneSpec{{freq: 880, dur: 0.022, vol: 0.10, decay: 18}}),
		sfxCopy:    synthToneSequence([]toneSpec{{freq: 1175, dur: 0.032, vol: 0.11, decay: 14}, {freq: 1568, dur: 0.045, vol: 0.08, decay: 14, delay: 0.028}}),
		sfxStart:   synthToneSequence([]toneSpec{{freq: 523.25, dur: 0.055, vol: 0.11, decay: 12}, {freq: 659.25, dur: 0.075, vol: 0.11, decay: 11, delay: 0.048}}),
		sfxConnect: synthToneSequence([]toneSpec{{freq: 659.25, dur: 0.14, vol: 0.14, decay: 7}, {freq: 987.77, dur: 0.24, vol: 0.13, decay: 6, delay: 0.085}}),
		sfxFail:    synthToneSequence([]toneSpec{{freq: 220, dur: 0.09, vol: 0.14, decay: 10}, {freq: 164.81, dur: 0.15, vol: 0.13, decay: 8, delay: 0.085}}),
	}

	var ctx *audio.Context
	if existing := audio.CurrentContext(); existing != nil {
		ctx = existing
	} else if hasAudioDevice() {
		ctx = audio.NewContext(audioSampleRate)
	} else if log != nil {
		log.Debug("GUI audio disabled: no reachable audio backend detected")
	}

	players := make(map[sfxKind]*audio.Player, len(samples))
	for kind, pcm := range samples {
		if len(pcm) > 0 && ctx != nil {
			players[kind] = ctx.NewPlayerFromBytes(pcm)
		}
	}

	return &soundBank{
		ctx:     ctx,
		players: players,
		log:     log,
	}
}

func hasAudioDevice() bool {
	if runtime.GOOS != "linux" {
		return true
	}
	if os.Getenv("PULSE_SERVER") != "" {
		return true
	}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" && filepath.IsAbs(xdg) {
		//nolint:gosec // checks existence of the user's own PulseAudio/PipeWire socket
		if _, err := os.Stat(filepath.Join(filepath.Clean(xdg), "pulse", "native")); err == nil {
			return true
		}
	}
	if entries, err := os.ReadDir("/dev/snd"); err == nil && len(entries) > 0 {
		return true
	}
	return false
}

func (s *soundBank) play(kind sfxKind) {
	if s == nil || s.muted {
		return
	}
	player, ok := s.players[kind]
	if !ok || player == nil {
		return
	}
	if err := player.Rewind(); err != nil && s.log != nil {
		s.log.Debug("GUI audio rewind: %v", err)
	}
	player.Play()
}

func (s *soundBank) close() {
	if s == nil {
		return
	}
	for _, player := range s.players {
		if player == nil {
			continue
		}
		player.PauseAndStopReading()
	}
	s.players = nil
}

func (s *soundBank) toggleMute() bool {
	if s == nil {
		return true
	}
	s.muted = !s.muted
	if !s.muted {
		s.play(sfxClick)
	}
	return s.muted
}

type toneSpec struct {
	freq  float64
	dur   float64
	vol   float64
	decay float64
	delay float64
}

// synthToneSequence generates crisp Switch-like glassy sine+harmonic PCM (16-bit LE stereo).
func synthToneSequence(tones []toneSpec) []byte {
	var totalSec float64
	for _, t := range tones {
		if end := t.delay + t.dur; end > totalSec {
			totalSec = end
		}
	}
	numSamples := int(math.Ceil(totalSec * audioSampleRate))
	if numSamples <= 0 {
		return nil
	}

	buf := make([]byte, numSamples*4)
	for i := 0; i < numSamples; i++ {
		now := float64(i) / audioSampleRate
		var mix float64
		for _, t := range tones {
			local := now - t.delay
			if local < 0 || local > t.dur {
				continue
			}
			attack := math.Min(1.0, local/0.002)
			env := attack * math.Exp(-t.decay*local)
			phase := 2 * math.Pi * t.freq * local
			wave := math.Sin(phase) + 0.18*math.Sin(2*phase)
			mix += wave * t.vol * env
		}
		if mix > 0.95 {
			mix = 0.95
		} else if mix < -0.95 {
			mix = -0.95
		}
		pcmVal := int(math.Round(mix * 32767))
		if pcmVal < 0 {
			pcmVal += 65536
		}
		sample := uint16(pcmVal & 0xffff)
		off := i * 4
		binary.LittleEndian.PutUint16(buf[off:], sample)
		binary.LittleEndian.PutUint16(buf[off+2:], sample)
	}
	return buf
}
