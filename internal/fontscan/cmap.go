package fontscan

import (
	"fmt"
	"sort"
)

func (f *Font) parseCmap() error {
	cmap, ok := f.tableBytes("cmap")
	if !ok {
		return fmt.Errorf("cmap table unreadable")
	}
	count, ok := u16(cmap, 2)
	if !ok {
		return fmt.Errorf("invalid cmap header")
	}
	for i := 0; i < int(count); i++ {
		rec := 4 + i*8
		platformID, _ := u16(cmap, rec)
		encodingID, _ := u16(cmap, rec+2)
		subOffset32, _ := u32(cmap, rec+4)
		subOffset := int(subOffset32)
		if subOffset <= 0 || subOffset+2 > len(cmap) {
			continue
		}
		format, _ := u16(cmap, subOffset)
		sub := CmapSubtable{
			PlatformID: platformID,
			EncodingID: encodingID,
			Format:     int(format),
			Offset:     subOffset,
		}
		switch format {
		case 0:
			sub.lookup = lookupFormat0(cmap, subOffset)
		case 4:
			sub.lookup = lookupFormat4(cmap, subOffset)
		case 6:
			sub.lookup = lookupFormat6(cmap, subOffset)
		case 12:
			sub.lookup = lookupFormat12(cmap, subOffset)
		default:
			continue
		}
		if sub.lookup != nil {
			f.Cmaps = append(f.Cmaps, sub)
		}
	}
	if len(f.Cmaps) == 0 {
		return fmt.Errorf("no supported cmap subtable")
	}
	sort.SliceStable(f.Cmaps, func(i, j int) bool { return cmapPriority(f.Cmaps[i]) < cmapPriority(f.Cmaps[j]) })
	return nil
}

func cmapPriority(s CmapSubtable) int {
	if s.PlatformID == 3 && s.EncodingID == 10 && s.Format == 12 {
		return 0
	}
	if s.PlatformID == 0 && s.Format == 12 {
		return 1
	}
	if s.PlatformID == 3 && s.EncodingID == 1 && s.Format == 4 {
		return 2
	}
	if s.PlatformID == 3 && s.Format == 4 {
		return 3
	}
	return 10 + s.Format
}

// CheckRune returns the first usable cmap mapping and explicit evidence.
func (f *Font) CheckRune(r rune) CmapEvidence {
	for _, sub := range f.Cmaps {
		glyph, mapped := sub.lookup(r)
		if !mapped {
			continue
		}
		ev := CmapEvidence{
			Found:          true,
			PlatformID:     sub.PlatformID,
			EncodingID:     sub.EncodingID,
			Format:         sub.Format,
			SubtableOffset: sub.Offset,
			GlyphID:        glyph,
		}
		if glyph == 0 {
			ev.Covered = false
			ev.Detail = fmt.Sprintf("cmap format %d maps U+%04X to glyph 0 (.notdef)", sub.Format, r)
			return ev
		}
		if f.NumGlyphs != 0 && int(glyph) >= int(f.NumGlyphs) {
			ev.Covered = false
			ev.Detail = fmt.Sprintf("cmap glyph %d is outside maxp numGlyphs=%d", glyph, f.NumGlyphs)
			return ev
		}
		ev.Covered = true
		ev.Detail = fmt.Sprintf("cmap format %d platform %d encoding %d maps U+%04X to glyph %d",
			sub.Format, sub.PlatformID, sub.EncodingID, r, glyph)
		return ev
	}
	return CmapEvidence{Found: false, Covered: false, Detail: fmt.Sprintf("no supported cmap subtable maps U+%04X", r)}
}

func lookupFormat0(b []byte, off int) func(rune) (uint16, bool) {
	return func(r rune) (uint16, bool) {
		if r > 0xFF || off+6+int(r) >= len(b) {
			return 0, false
		}
		return uint16(b[off+6+int(r)]), true
	}
}

func lookupFormat6(b []byte, off int) func(rune) (uint16, bool) {
	first, ok1 := u16(b, off+6)
	count, ok2 := u16(b, off+8)
	if !ok1 || !ok2 {
		return func(rune) (uint16, bool) { return 0, false }
	}
	return func(r rune) (uint16, bool) {
		if uint32(r) < uint32(first) || uint32(r) >= uint32(first)+uint32(count) {
			return 0, false
		}
		index := off + 10 + 2*(int(r)-int(first))
		return u16(b, index)
	}
}

func lookupFormat12(b []byte, off int) func(rune) (uint16, bool) {
	groups, ok := u32(b, off+12)
	if !ok {
		return func(rune) (uint16, bool) { return 0, false }
	}
	type group struct{ start, end, glyph uint32 }
	gs := make([]group, 0, groups)
	for i := uint32(0); i < groups; i++ {
		rec := off + 16 + int(i)*12
		start, ok1 := u32(b, rec)
		end, ok2 := u32(b, rec+4)
		glyph, ok3 := u32(b, rec+8)
		if !ok1 || !ok2 || !ok3 {
			break
		}
		gs = append(gs, group{start, end, glyph})
	}
	return func(r rune) (uint16, bool) {
		c := uint32(r)
		for _, g := range gs {
			if c >= g.start && c <= g.end {
				return uint16(g.glyph + (c - g.start)), true
			}
		}
		return 0, false
	}
}
