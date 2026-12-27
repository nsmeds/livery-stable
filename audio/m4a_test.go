package audio_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/nsmeds/livery-stable/audio"
)

func box(name string, parts ...[]byte) []byte {
	payload := bytes.Join(parts, nil)
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	out = append(out, name...)
	return append(out, payload...)
}

// box64 builds a box using the 64-bit size form.
func box64(name string, payload []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, 1)
	out = append(out, name...)
	out = binary.BigEndian.AppendUint64(out, uint64(16+len(payload)))
	return append(out, payload...)
}

func ftyp() []byte { return box("ftyp", []byte("M4A \x00\x00\x00\x00")) }

func mvhdV0(timescale, duration uint32) []byte {
	b := make([]byte, 12) // version, flags, creation and modification times
	b = binary.BigEndian.AppendUint32(b, timescale)
	b = binary.BigEndian.AppendUint32(b, duration)
	return box("mvhd", b)
}

func mvhdV1(timescale uint32, duration uint64) []byte {
	b := make([]byte, 20) // version, flags, 64-bit creation and modification times
	b[0] = 1
	b = binary.BigEndian.AppendUint32(b, timescale)
	b = binary.BigEndian.AppendUint64(b, duration)
	return box("mvhd", b)
}

func track(handler string) []byte {
	return box("trak", box("mdia", box("hdlr", make([]byte, 8), []byte(handler))))
}

func TestDetectFormat_MP4Brands(t *testing.T) {
	cases := []struct {
		brand string
		ok    bool
	}{
		{"M4A ", true},
		{"mp42", true},
		{"isom", true},
		{"heic", false}, // iPhone photo
		{"qt  ", false}, // QuickTime movie
	}
	for _, tc := range cases {
		t.Run(tc.brand, func(t *testing.T) {
			got, err := audio.DetectFormat([]byte("\x00\x00\x00\x20ftyp" + tc.brand))
			if tc.ok && (err != nil || got != audio.M4A) {
				t.Errorf("DetectFormat() = %q, %v, want %q", got, err, audio.M4A)
			}
			if !tc.ok && err == nil {
				t.Errorf("DetectFormat() = %q, want an error", got)
			}
		})
	}
}

func TestDuration_M4A(t *testing.T) {
	mdat := box("mdat", make([]byte, 101))
	cases := []struct {
		name string
		data [][]byte
	}{
		{"metadata before audio", [][]byte{ftyp(), box("moov", mvhdV0(1000, 2500), track("soun")), mdat}},
		{"metadata after audio", [][]byte{ftyp(), mdat, box("moov", mvhdV0(1000, 2500), track("soun"))}},
		{"64-bit box size", [][]byte{ftyp(), box64("mdat", make([]byte, 50)), box("moov", mvhdV0(1000, 2500), track("soun"))}},
		{"64-bit duration", [][]byte{ftyp(), box("moov", mvhdV1(48000, 120000), track("soun")), mdat}},
		{"track listed before header", [][]byte{ftyp(), box("moov", track("soun"), mvhdV0(1000, 2500)), mdat}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Join(tc.data, nil)
			got, err := audio.Duration(audio.M4A, bytes.NewReader(data), int64(len(data)))
			if err != nil {
				t.Fatalf("Duration() error = %v", err)
			}
			assertDuration(t, got, 2500*time.Millisecond)
		})
	}
}

func TestDuration_M4A_NotPlayableAudio(t *testing.T) {
	truncated := box("moov", mvhdV0(1000, 2500), track("soun"))
	truncated = truncated[:len(truncated)-4]

	cases := []struct {
		name string
		data []byte
	}{
		{"video", box("moov", mvhdV0(1000, 2500), track("soun"), track("vide"))},
		{"no audio track", box("moov", mvhdV0(1000, 2500))},
		{"no metadata", box("mdat", make([]byte, 100))},
		{"truncated", truncated},
		{"box smaller than its header", []byte("\x00\x00\x00\x04moov")},
		{"64-bit size overflow", append([]byte("\x00\x00\x00\x01mdat"), bytes.Repeat([]byte{0xff}, 8)...)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := append(ftyp(), tc.data...)
			_, err := audio.Duration(audio.M4A, bytes.NewReader(data), int64(len(data)))
			if !errors.Is(err, audio.ErrNotPlayableAudio) {
				t.Errorf("Duration() error = %v, want %v", err, audio.ErrNotPlayableAudio)
			}
		})
	}
}

// A missing duration doesn't mean the audio is unplayable, so it must be
// distinguishable from files that should be rejected.
func TestDuration_M4A_UnknownDuration(t *testing.T) {
	cases := []struct {
		name string
		mvhd []byte
	}{
		{"zero duration", mvhdV0(1000, 0)},
		{"zero timescale", mvhdV0(0, 2500)},
		{"unknown marker", mvhdV0(1000, math.MaxUint32)},
		{"too large", mvhdV1(1, math.MaxUint64)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := append(ftyp(), box("moov", tc.mvhd, track("soun"))...)
			_, err := audio.Duration(audio.M4A, bytes.NewReader(data), int64(len(data)))
			if err == nil || errors.Is(err, audio.ErrNotPlayableAudio) {
				t.Errorf("Duration() error = %v, want an unknown-duration error", err)
			}
		})
	}
}
