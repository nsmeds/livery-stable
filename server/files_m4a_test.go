package server_test

import (
	"encoding/binary"
	"encoding/json"
	"net/http"
	"testing"
)

func mp4Box(name string, payload ...byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	out = append(out, name...)
	return append(out, payload...)
}

// m4aFixture builds a 2.5 second MP4 container with one track of the given
// handler type ("soun" for audio, "vide" for video).
func m4aFixture(handler string) []byte {
	header := make([]byte, 12)
	header = binary.BigEndian.AppendUint32(header, 1000) // timescale
	header = binary.BigEndian.AppendUint32(header, 2500) // duration
	hdlr := mp4Box("hdlr", append(make([]byte, 8), handler...)...)
	trak := mp4Box("trak", mp4Box("mdia", hdlr...)...)
	moov := mp4Box("moov", append(mp4Box("mvhd", header...), trak...)...)
	return append(mp4Box("ftyp", []byte("mp42\x00\x00\x00\x00")...), moov...)
}

func TestUploadFile_M4A(t *testing.T) {
	srv := newTestServer(t)
	email := uniqueEmail()
	t.Cleanup(func() { deleteUserByEmail(t, email) })
	cookie := createUserAndLogin(t, srv, email, "password123")

	rec := uploadHelper(t, srv, cookie, "voice memo.m4a", m4aFixture("soun"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp["format"] != "m4a" {
		t.Errorf("format = %v, want %q", resp["format"], "m4a")
	}
	if resp["duration_seconds"] != 2.5 {
		t.Errorf("duration_seconds = %v, want 2.5", resp["duration_seconds"])
	}
}

func TestUploadFile_RejectsVideo(t *testing.T) {
	srv := newTestServer(t)
	email := uniqueEmail()
	t.Cleanup(func() { deleteUserByEmail(t, email) })
	cookie := createUserAndLogin(t, srv, email, "password123")

	rec := uploadHelper(t, srv, cookie, "clip.mp4", m4aFixture("vide"))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d, body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
}
