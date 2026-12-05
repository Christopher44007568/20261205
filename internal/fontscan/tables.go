package fontscan

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

func (f *Font) parseDirectory() error {
	if len(f.Data) < 12 {
		return fmt.Errorf("font file is too short for SFNT header")
	}
	numTables, ok := u16(f.Data, 4)
	if !ok {
		return fmt.Errorf("invalid SFNT table count")
	}
	for i := 0; i < int(numTables); i++ {
		record := 12 + i*16
		if record+16 > len(f.Data) {
			return fmt.Errorf("SFNT table directory truncated at record %d", i)
		}
		tag := string(f.Data[record : record+4])
		checksum := binary.BigEndian.Uint32(f.Data[record+4 : record+8])
		offset := int(binary.BigEndian.Uint32(f.Data[record+8 : record+12]))
		length := int(binary.BigEndian.Uint32(f.Data[record+12 : record+16]))
		f.Tables[tag] = Table{Tag: tag, Checksum: checksum, Offset: offset, Length: length}
	}
	if _, ok := f.Tables["cmap"]; !ok {
		return fmt.Errorf("font has no cmap table")
	}
	return nil
}

func (f *Font) parseHeadMetrics() error {
	head, ok := f.tableBytes("head")
	if !ok {
		return fmt.Errorf("font has no readable head table")
	}
	units, ok := u16(head, 18)
	if !ok || units == 0 {
		return fmt.Errorf("invalid unitsPerEm")
	}
	f.UnitsPerEm = units
	format, _ := i16(head, 50)
	f.IndexToLocFmt = format
	return nil
}

func (f *Font) parseHorizontalMetrics() error {
	hhea, ok := f.tableBytes("hhea")
	if !ok {
		return fmt.Errorf("font has no hhea table")
	}
	ascender, _ := i16(hhea, 4)
	descender, _ := i16(hhea, 6)
	lineGap, _ := i16(hhea, 8)
	numMetrics, ok := u16(hhea, 34)
	if !ok || numMetrics == 0 {
		return fmt.Errorf("invalid numberOfHMetrics")
	}
	f.Ascender = ascender
	f.Descender = descender
	f.LineGap = lineGap
	f.NumHMetrics = numMetrics
	return nil
}

func (f *Font) parseMaxp() error {
	maxp, ok := f.tableBytes("maxp")
	if !ok || len(maxp) < 6 {
		return fmt.Errorf("font has no readable maxp table")
	}
	numGlyphs, ok := u16(maxp, 4)
	if !ok {
		return fmt.Errorf("invalid numGlyphs")
	}
	f.NumGlyphs = numGlyphs
	return nil
}

func (f *Font) parseFamilyName() string {
	name, ok := f.tableBytes("name")
	if !ok || len(name) < 6 {
		return ""
	}
	count, _ := u16(name, 2)
	stringOffset, _ := u16(name, 4)
	for i := 0; i < int(count); i++ {
		rec := 6 + i*12
		if rec+12 > len(name) {
			break
		}
		platformID, _ := u16(name, rec)
		encodingID, _ := u16(name, rec+2)
		nameID, _ := u16(name, rec+6)
		length, _ := u16(name, rec+8)
		offset, _ := u16(name, rec+10)
		if nameID != 1 {
			continue
		}
		start := int(stringOffset) + int(offset)
		raw := name[start : start+int(length)]
		if platformID == 3 || platformID == 0 {
			return decodeUTF16BE(raw)
		}
		if platformID == 1 {
			return string(raw)
		}
		_ = encodingID
	}
	return ""
}

func decodeUTF16BE(raw []byte) string {
	if len(raw)%2 != 0 {
		raw = raw[:len(raw)-1]
	}
	units := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		units = append(units, uint16(raw[i])<<8|uint16(raw[i+1]))
	}
	return string(utf16.Decode(units))
}

// AdvanceEm returns the horizontal advance in em units for a glyph.
func (f *Font) AdvanceEm(glyphID uint16) (float64, bool) {
	hmtx, ok := f.tableBytes("hmtx")
	if !ok || f.NumHMetrics == 0 {
		return 0, false
	}
	metricIndex := int(glyphID)
	if metricIndex >= int(f.NumHMetrics) {
		metricIndex = int(f.NumHMetrics) - 1
	}
	advance, ok := u16(hmtx, metricIndex*4)
	if !ok {
		return 0, false
	}
	return float64(advance) / float64(f.UnitsPerEm), true
}

func (f *Font) NaturalLineHeightEm() float64 {
	if f.UnitsPerEm == 0 {
		return 1.2
	}
	return float64(f.Ascender-f.Descender+f.LineGap) / float64(f.UnitsPerEm)
}
