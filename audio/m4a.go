package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"time"
)

// ErrNotPlayableAudio means a file's container was recognized but it can't be
// treated as audio: it holds video, has no audio track, or is damaged.
var ErrNotPlayableAudio = errors.New("audio: not a playable audio file")

// maxMP4Boxes bounds how many boxes are read at one level, so a crafted file
// can't keep the parser busy. Real files have far fewer.
const maxMP4Boxes = 4096

// isM4ABrand reports whether an MP4 "major brand" may hold plain audio. Some
// recorders use generic brands shared with video, so durationM4A also checks
// the tracks inside.
func isM4ABrand(brand string) bool {
	switch brand {
	case "M4A ", "mp41", "mp42", "isom", "iso2", "iso4", "iso5", "iso6":
		return true
	}
	return false
}

// durationM4A reads the overall duration from the movie header, after
// checking that the file contains audio and no video. Both AAC and Apple
// Lossless use this container.
func durationM4A(r io.ReadSeeker, size int64) (time.Duration, error) {
	var (
		foundMovie, hasAudio, hasVideo bool
		timescale                      uint32
		units                          uint64
	)
	err := walkMP4Boxes(r, 0, size, func(name string, start, end int64) error {
		if name != "moov" {
			return nil
		}
		foundMovie = true
		return walkMP4Boxes(r, start, end, func(name string, start, end int64) error {
			switch name {
			case "mvhd":
				var err error
				timescale, units, err = readMP4MovieHeader(r, start, end)
				return err
			case "trak":
				handler, err := readMP4TrackHandler(r, start, end)
				hasAudio = hasAudio || handler == "soun"
				hasVideo = hasVideo || handler == "vide"
				return err
			}
			return nil
		})
	})
	switch {
	case err != nil:
		return 0, fmt.Errorf("%w: m4a: %v", ErrNotPlayableAudio, err)
	case !foundMovie:
		return 0, fmt.Errorf("%w: m4a: missing moov box", ErrNotPlayableAudio)
	case hasVideo:
		return 0, fmt.Errorf("%w: m4a: contains video", ErrNotPlayableAudio)
	case !hasAudio:
		return 0, fmt.Errorf("%w: m4a: no audio track", ErrNotPlayableAudio)
	case timescale == 0 || units == 0:
		return 0, errors.New("m4a: duration not declared")
	}

	nanoseconds := float64(units) / float64(timescale) * float64(time.Second)
	if nanoseconds >= math.MaxInt64 {
		return 0, errors.New("m4a: duration out of range")
	}
	return time.Duration(nanoseconds), nil
}

// walkMP4Boxes calls visit with the name and payload bounds of each box
// between start and end. visit may move the reader.
func walkMP4Boxes(r io.ReadSeeker, start, end int64, visit func(name string, start, end int64) error) error {
	pos := start
	for count := 0; pos < end; count++ {
		if count == maxMP4Boxes {
			return errors.New("too many boxes")
		}
		var header [8]byte
		if err := readMP4At(r, pos, end, header[:]); err != nil {
			return err
		}
		headerSize := int64(8)
		boxSize := uint64(binary.BigEndian.Uint32(header[:4]))
		switch boxSize {
		case 0: // extends to the end of the enclosing space
			boxSize = uint64(end - pos)
		case 1: // the real size follows as 64 bits
			var large [8]byte
			if err := readMP4At(r, pos+8, end, large[:]); err != nil {
				return err
			}
			headerSize = 16
			boxSize = binary.BigEndian.Uint64(large[:])
		}
		if boxSize < uint64(headerSize) || boxSize > uint64(end-pos) {
			return fmt.Errorf("invalid size for box %q", header[4:])
		}

		next := pos + int64(boxSize)
		if err := visit(string(header[4:]), pos+headerSize, next); err != nil {
			return err
		}
		pos = next
	}
	return nil
}

// readMP4MovieHeader returns the time units per second and the duration in
// those units. The duration is 0 when the file marks it as unknown.
func readMP4MovieHeader(r io.ReadSeeker, start, end int64) (uint32, uint64, error) {
	var version [1]byte
	if err := readMP4At(r, start, end, version[:]); err != nil {
		return 0, 0, err
	}
	if version[0] == 1 {
		var b [12]byte
		if err := readMP4At(r, start+20, end, b[:]); err != nil {
			return 0, 0, err
		}
		units := binary.BigEndian.Uint64(b[4:])
		if units == math.MaxUint64 {
			units = 0
		}
		return binary.BigEndian.Uint32(b[:4]), units, nil
	}

	var b [8]byte
	if err := readMP4At(r, start+12, end, b[:]); err != nil {
		return 0, 0, err
	}
	units := binary.BigEndian.Uint32(b[4:])
	if units == math.MaxUint32 {
		units = 0
	}
	return binary.BigEndian.Uint32(b[:4]), uint64(units), nil
}

// readMP4TrackHandler returns a track's media type, such as "soun" or "vide".
func readMP4TrackHandler(r io.ReadSeeker, start, end int64) (string, error) {
	var handler [4]byte
	err := walkMP4Boxes(r, start, end, func(name string, start, end int64) error {
		if name != "mdia" {
			return nil
		}
		return walkMP4Boxes(r, start, end, func(name string, start, end int64) error {
			if name != "hdlr" {
				return nil
			}
			return readMP4At(r, start+8, end, handler[:])
		})
	})
	return string(handler[:]), err
}

// readMP4At fills b from offset pos, without reading past end.
func readMP4At(r io.ReadSeeker, pos, end int64, b []byte) error {
	if end-pos < int64(len(b)) {
		return io.ErrUnexpectedEOF
	}
	if _, err := r.Seek(pos, io.SeekStart); err != nil {
		return err
	}
	_, err := io.ReadFull(r, b)
	return err
}
