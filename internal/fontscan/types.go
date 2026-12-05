package fontscan

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
)

// Table is one SFNT table directory entry.
type Table struct {
	Tag      string
	Checksum uint32
	Offset   int
	Length   int
}

// CmapEvidence is observable evidence from the font's cmap table.
type CmapEvidence struct {
	Found          bool   `json:"found"`
	Covered        bool   `json:"covered"`
	PlatformID     uint16 `json:"platformId,omitempty"`
	EncodingID     uint16 `json:"encodingId,omitempty"`
	Format         int    `json:"format,omitempty"`
	SubtableOffset int    `json:"subtableOffset,omitempty"`
	GlyphID        uint16 `json:"glyphId,omitempty"`
	Detail         string `json:"detail"`
}

// Font is a parsed local SFNT/OpenType font.
type Font struct {
	ID            string
	Path          string
	Format        string
	Data          []byte
	Tables        map[string]Table
	SHA256        string
	UnitsPerEm    uint16
	Ascender      int16
	Descender     int16
	LineGap       int16
	NumGlyphs     uint16
	NumHMetrics   uint16
	IndexToLocFmt int16
	FamilyName    string
	Cmaps         []CmapSubtable
}

// CmapSubtable is a parsed Unicode cmap subtable.
type CmapSubtable struct {
	PlatformID uint16
	EncodingID uint16
	Format     int
	Offset     int
	lookup     func(rune) (uint16, bool)
}

// Open reads and parses a font file. Coverage decisions are based on the
// binary tables, never on the file or family name.
func Open(id, path, format string) (*Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read font %q: %w", path, err)
	}
	sum := sha256.Sum256(data)
	font := &Font{
		ID:     id,
		Path:   path,
		Format: format,
		Data:   data,
		Tables: make(map[string]Table),
		SHA256: hex.EncodeToString(sum[:]),
	}
	if err := font.parseDirectory(); err != nil {
		return nil, err
	}
	if err := font.parseHeadMetrics(); err != nil {
		return nil, err
	}
	if err := font.parseHorizontalMetrics(); err != nil {
		return nil, err
	}
	if err := font.parseMaxp(); err != nil {
		return nil, err
	}
	font.FamilyName = font.parseFamilyName()
	if err := font.parseCmap(); err != nil {
		return nil, err
	}
	return font, nil
}

func (f *Font) tableBytes(tag string) ([]byte, bool) {
	table, ok := f.Tables[tag]
	if !ok {
		return nil, false
	}
	if table.Offset < 0 || table.Length < 0 || table.Offset+table.Length > len(f.Data) {
		return nil, false
	}
	return f.Data[table.Offset : table.Offset+table.Length], true
}

func u16(b []byte, offset int) (uint16, bool) {
	if offset < 0 || offset+2 > len(b) {
		return 0, false
	}
	return uint16(b[offset])<<8 | uint16(b[offset+1]), true
}

func u32(b []byte, offset int) (uint32, bool) {
	if offset < 0 || offset+4 > len(b) {
		return 0, false
	}
	return uint32(b[offset])<<24 | uint32(b[offset+1])<<16 |
		uint32(b[offset+2])<<8 | uint32(b[offset+3]), true
}

func i16(b []byte, offset int) (int16, bool) {
	v, ok := u16(b, offset)
	return int16(v), ok
}
