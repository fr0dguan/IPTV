package main

import (
	"bytes"
	"math"
	"slices"
)

// Lightweight MPEG transport stream inspection for devices without an external decoder.
// Ignore incomplete PSI sections and leave unknown values unset.
func inspectTS(s *Sample, b []byte) {
	var video []byte
	for off := 0; off+188 <= len(b); off += 188 {
		p := b[off : off+188]
		if p[0] != 0x47 {
			return
		}
		if p[3]&16 == 0 {
			continue
		}
		i := 4
		if p[3]&32 != 0 {
			i += int(p[4]) + 1
		}
		if i+9 > 188 || p[1]&64 == 0 {
			continue
		}
		p = p[i:]
		if p[0] == 0 && p[1] == 0 && p[2] == 1 && p[3]&0xf0 == 0xe0 {
			if s.Height == 0 {
				video = p[9+min(len(p)-9, int(p[8])):]
				inspectSPS(s, video)
			}
			continue
		}
		start := int(p[0]) + 1
		if start+16 > len(p) || p[start] != 2 || p[start+1]&0xf0 != 0xb0 {
			continue
		}
		p = p[start:]
		end := int(p[1]&15)*256 + int(p[2]) - 1
		if end > len(p) || end < 12 {
			continue
		}
		for j := 12 + int(p[10]&15)*256 + int(p[11]); j+5 <= end; {
			switch p[j] {
			case 0x1b:
				s.Codec = "H264"
			case 0x24:
				s.Codec = "H265"
			case 0x02:
				s.Codec = "其他"
			case 0x03, 0x04:
				s.Audio = "mp2"
			case 0x0f, 0x11:
				s.Audio = "aac"
			case 0x81:
				s.Audio = "ac3"
			}
			j += 5 + int(p[j+3]&15)*256 + int(p[j+4])
		}
		if s.Height != 0 && s.Audio != "" {
			break
		}
	}
}

type bits struct {
	buf []byte
	pos int
	bad bool
}

func (b *bits) read(n int) int {
	if n > 32 || b.pos+n > len(b.buf)*8 {
		b.bad = true
		return 0
	}
	v := 0
	for range n {
		v = v*2 + int(b.buf[b.pos/8]>>(7-b.pos%8)&1)
		b.pos++
	}
	return v
}
func (b *bits) ue() int {
	i := 0
	for b.read(1) == 0 {
		if b.bad || i >= 23 {
			b.bad = true
			return 0
		}
		i++
	}
	return (1 << i) - 1 + b.read(i)
}
func inspectSPS(s *Sample, v []byte) {
	for len(v) > 4 {
		i := bytes.Index(v, []byte{0, 0, 1})
		if i < 0 || i+4 >= len(v) {
			return
		}
		v = v[i+3:]
		if v[0]&0x9f != 7 {
			v = v[1:]
			continue
		}
		b := bits{buf: bytes.ReplaceAll(v[1:], []byte{0, 0, 3}, []byte{0, 0})}
		profile := b.read(8)
		b.read(16)
		b.ue()
		if !slices.Contains([]int{66, 77, 88, 100, 110, 122, 244}, profile) {
			return
		}
		if profile >= 100 {
			if b.ue() != 1 {
				return
			}
			b.ue()
			b.ue()
			b.read(1)
			if b.read(1) != 0 {
				return
			}
		}
		b.ue()
		switch b.ue() {
		case 0:
			b.ue()
		case 1:
			b.read(1)
			b.ue()
			b.ue()
			n := b.ue()
			if n > 255 {
				return
			}
			for range n {
				b.ue()
			}
		case 2:
		default:
			return
		}
		b.ue()
		b.read(1)
		w, h := 16*(b.ue()+1), 16*(b.ue()+1)
		frame := b.read(1)
		if frame == 0 {
			b.read(1)
		}
		b.read(1)
		if b.read(1) == 1 {
			w -= 2 * (b.ue() + b.ue())
			h -= 2 * (b.ue() + b.ue())
		}
		h *= 2 - frame
		if b.bad || w < 64 || w > 16384 || h < 64 || h > 8640 {
			return
		}
		s.Width = w
		s.Height = h
		s.Interlaced = frame == 0
		s.Codec = "H264"
		if b.read(1) == 0 {
			return
		}
		if b.read(1) != 0 && b.read(8) == 255 {
			b.read(32)
		}
		if b.read(1) != 0 {
			b.read(1)
		}
		if b.read(1) != 0 {
			b.read(4)
			if b.read(1) != 0 {
				b.read(24)
			}
		}
		if b.read(1) != 0 {
			b.ue()
			b.ue()
		}
		if b.read(1) != 0 {
			ticks := b.read(32)
			scale := b.read(32)
			fps := float64(scale) / (2 * float64(ticks))
			if !b.bad && fps >= 1 && fps <= 240 {
				s.FPS = math.Round(fps*100) / 100
			}
		}
		return
	}
}
