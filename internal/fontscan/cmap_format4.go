package fontscan

func lookupFormat4(b []byte, off int) func(rune) (uint16, bool) {
	segCountX2, ok := u16(b, off+6)
	if !ok || segCountX2 == 0 || segCountX2%2 != 0 {
		return func(rune) (uint16, bool) { return 0, false }
	}
	segCount := int(segCountX2 / 2)
	endStart := off + 14
	startStart := endStart + 2*segCount + 2
	deltaStart := startStart + 2*segCount
	rangeStart := deltaStart + 2*segCount

	endCodes := make([]uint16, segCount)
	startCodes := make([]uint16, segCount)
	deltas := make([]int16, segCount)
	ranges := make([]uint16, segCount)
	for i := 0; i < segCount; i++ {
		endCodes[i], _ = u16(b, endStart+2*i)
		startCodes[i], _ = u16(b, startStart+2*i)
		d, _ := i16(b, deltaStart+2*i)
		deltas[i] = d
		ranges[i], _ = u16(b, rangeStart+2*i)
	}

	return func(r rune) (uint16, bool) {
		c := uint16(r)
		seg := -1
		for i := 0; i < segCount; i++ {
			if c <= endCodes[i] {
				if c >= startCodes[i] {
					seg = i
				}
				break
			}
		}
		if seg < 0 {
			return 0, false
		}
		if ranges[seg] == 0 {
			return uint16(int(c)+int(deltas[seg])) & 0xFFFF, true
		}
		fieldOffset := rangeStart + 2*seg
		glyphOffset := fieldOffset + int(ranges[seg]) + 2*(int(c)-int(startCodes[seg]))
		glyph, ok := u16(b, glyphOffset)
		if !ok {
			return 0, false
		}
		if glyph == 0 {
			return 0, true
		}
		return uint16(int(glyph)+int(deltas[seg])) & 0xFFFF, true
	}
}
