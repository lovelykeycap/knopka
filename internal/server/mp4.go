package server

import (
	"encoding/binary"
	"io"
)

// Each box needs at most three eight-byte reads. The budget is shared
// across tracks, and only the fixed path to sample descriptions is walked.
const mp4BoxLimit = 2048

type mp4Probe struct {
	file        io.ReadSeeker
	left        int
	buf         [8]byte
	audio       bool
	needsCompat bool
}

func inspectMP4(file io.ReadSeeker) (hasAudio, needsCompatibility bool) {
	pos, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return false, false
	}
	defer file.Seek(pos, io.SeekStart)
	end, err := file.Seek(0, io.SeekEnd)
	if err != nil {
		return false, false
	}
	p := mp4Probe{file: file, left: mp4BoxLimit}
	p.boxes("", 0, end, mp4BoxLimit)
	return p.audio, p.needsCompat
}

func (p *mp4Probe) read(offset int64) bool {
	if _, err := p.file.Seek(offset, io.SeekStart); err != nil {
		return false
	}
	_, err := io.ReadFull(p.file, p.buf[:])
	return err == nil
}

func (p *mp4Probe) boxes(parent string, pos, end int64, count uint32) {
	for end-pos >= 8 && count > 0 && p.left > 0 && !(p.audio && p.needsCompat) {
		count--
		p.left--
		if !p.read(pos) {
			return
		}
		kind := string(p.buf[4:])
		size := int64(binary.BigEndian.Uint32(p.buf[:4]))
		header := int64(8)
		switch size {
		case 0:
			size = end - pos
		case 1:
			header = 16
			if end-pos < header || !p.read(pos+8) {
				return
			}
			size = int64(binary.BigEndian.Uint64(p.buf[:]))
		}
		if size < header || size > end-pos {
			return
		}
		body := pos + header
		pos += size // Skip all payloads, including mdat, unless listed below.
		switch parent + "/" + kind {
		case "/moov", "moov/trak", "trak/mdia", "mdia/minf", "minf/stbl":
			p.boxes(kind, body, pos, mp4BoxLimit)
		case "mdia/hdlr":
			// Skip version/flags, then read pre_defined and handler_type.
			if pos-body >= 12 && p.read(body+4) && string(p.buf[4:]) == "soun" {
				p.audio = true
			}
		case "stbl/stsd":
			// Version/flags and entry_count precede the sample entry boxes.
			if pos-body >= 8 && p.read(body) {
				p.boxes(kind, body+8, pos, binary.BigEndian.Uint32(p.buf[4:]))
			}
		case "stsd/Opus", "stsd/av01":
			p.needsCompat = true
		}
	}
}
