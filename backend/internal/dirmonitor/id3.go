// Package dirmonitor — a minimal ID3v2 reader: the Artist, Title and
// Comment frames SDRTrunk writes, from v2.3 or v2.4 tags.
package dirmonitor

import (
	"io"
	"os"
	"strings"
)

// maxID3Bytes caps the tag read so a crafted size can't exhaust memory.
const maxID3Bytes = 1 << 20

// id3Meta holds the ID3 tag fields we care about.
type id3Meta struct {
	artist  string
	title   string
	comment string
}

// readID3File reads the tags of the file at path, or nil when it has none
// or can't be read.
func readID3File(path string) *id3Meta {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	m, err := readID3Tags(f)
	if err != nil {
		return nil
	}
	return m
}

// readID3Tags reads ID3v2 tags from an MP3 file. Returns nil if no tags found.
func readID3Tags(f *os.File) (*id3Meta, error) {
	buf, version, err := readID3Block(f)
	if err != nil || buf == nil {
		return nil, err
	}
	m := &id3Meta{}
	for pos := 10; pos+10 <= len(buf); {
		id, data, ok := id3FrameAt(buf, pos, version)
		if !ok {
			break
		}
		m.set(id, data)
		pos += 10 + len(data)
	}
	if m.artist == "" && m.title == "" && m.comment == "" {
		return nil, nil
	}
	return m, nil
}

// readID3Block reads the whole tag, header included, and its major version
// (3 = ID3v2.3, 4 = ID3v2.4). It returns a nil block when there is no tag.
func readID3Block(f *os.File) ([]byte, byte, error) {
	header := make([]byte, 10)
	if _, err := f.Read(header); err != nil {
		return nil, 0, err
	}
	if string(header[0:3]) != "ID3" {
		return nil, 0, nil
	}
	size := syncsafeInt(header[6:10])
	if size <= 0 || size > maxID3Bytes {
		return nil, 0, nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, 0, err
	}
	buf := make([]byte, 10+size)
	if _, err := io.ReadFull(f, buf); err != nil {
		return nil, 0, err
	}
	return buf, header[3], nil
}

// id3FrameAt reads the frame at pos: its id and body. It reports false at
// the padding or a frame that runs past the tag.
func id3FrameAt(buf []byte, pos int, version byte) (string, []byte, bool) {
	if buf[pos] == 0 {
		return "", nil, false // padding
	}
	var size int
	if version == 4 {
		size = syncsafeInt(buf[pos+4 : pos+8])
	} else {
		size = int(buf[pos+4])<<24 | int(buf[pos+5])<<16 | int(buf[pos+6])<<8 | int(buf[pos+7])
	}
	if size <= 0 || pos+10+size > len(buf) {
		return "", nil, false
	}
	return string(buf[pos : pos+4]), buf[pos+10 : pos+10+size], true
}

// syncsafeInt decodes 4 bytes of 7 bits each, as ID3v2 writes sizes.
func syncsafeInt(b []byte) int {
	return int(b[0])<<21 | int(b[1])<<14 | int(b[2])<<7 | int(b[3])
}

func (m *id3Meta) set(id string, data []byte) {
	switch id {
	case "TPE1":
		m.artist = extractID3Text(data)
	case "TIT2":
		m.title = extractID3Text(data)
	case "COMM":
		m.comment = extractID3Comment(data)
	}
}

// extractID3Text extracts a text string from an ID3v2 text frame: UTF-16
// when its encoding byte is 1, else ISO-8859-1 or UTF-8 read as is.
func extractID3Text(data []byte) string {
	if len(data) < 2 {
		return ""
	}
	if data[0] == 1 {
		return decodeUTF16(data[1:])
	}
	return strings.TrimRight(string(data[1:]), "\x00")
}

// extractID3Comment extracts text from a COMM frame (encoding + 3-byte lang + short desc + \0 + text).
func extractID3Comment(data []byte) string {
	if len(data) < 5 {
		return ""
	}
	// Skip encoding byte + 3-byte language code.
	payload := data[4:]
	// Find the null terminator after the short description.
	idx := strings.IndexByte(string(payload), 0)
	if idx >= 0 && idx+1 < len(payload) {
		return strings.TrimRight(string(payload[idx+1:]), "\x00")
	}
	return strings.TrimRight(string(payload), "\x00")
}

// decodeUTF16 decodes a UTF-16 byte slice (with optional BOM) to a Go
// string, stopping at a NUL. Without a BOM it is big-endian.
func decodeUTF16(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	littleEndian, start := utf16ByteOrder(b)
	var runes []rune
	for i := start; i+1 < len(b); i += 2 {
		cp := uint16(b[i])<<8 | uint16(b[i+1])
		if littleEndian {
			cp = uint16(b[i+1])<<8 | uint16(b[i])
		}
		if cp == 0 {
			break
		}
		runes = append(runes, rune(cp))
	}
	return string(runes)
}

// utf16ByteOrder reads the byte-order mark, and where the text starts.
func utf16ByteOrder(b []byte) (littleEndian bool, start int) {
	switch {
	case b[0] == 0xFF && b[1] == 0xFE:
		return true, 2
	case b[0] == 0xFE && b[1] == 0xFF:
		return false, 2
	}
	return false, 0
}
