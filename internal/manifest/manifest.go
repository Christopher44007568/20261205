package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Font struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Family          string   `json:"family"`
	File            string   `json:"file"`
	Format          string   `json:"format"`
	Source          string   `json:"source"`
	Role            string   `json:"role"`
	DeclaredScripts []string `json:"declaredScripts"`
	Note            string   `json:"note,omitempty"`
}

type Manifest struct {
	SchemaVersion   string `json:"schemaVersion"`
	ManifestVersion string `json:"manifestVersion"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	FontRoot        string `json:"fontRoot"`
	Fonts           []Font `json:"fonts"`
	Dir             string `json:"-"`
}

type Language struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	NativeLabel  string   `json:"nativeLabel"`
	Script       string   `json:"script"`
	Text         string   `json:"text"`
	CandidateIDs []string `json:"candidateIds"`
}

type StringsFile struct {
	SchemaVersion  string     `json:"schemaVersion"`
	StringsVersion string     `json:"stringsVersion"`
	Name           string     `json:"name"`
	Languages      []Language `json:"languages"`
}

type Bundle struct {
	Dir      string
	Manifest *Manifest
	Strings  *StringsFile
}

func Load(dataDir string) (*Bundle, error) {
	if dataDir == "" {
		dataDir = "data"
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dataDir, "font-manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("load font manifest: %w", err)
	}
	stringsBytes, err := os.ReadFile(filepath.Join(dataDir, "test-strings.json"))
	if err != nil {
		return nil, fmt.Errorf("load test strings: %w", err)
	}
	m := &Manifest{Dir: dataDir}
	if err := json.Unmarshal(manifestBytes, m); err != nil {
		return nil, fmt.Errorf("parse font manifest: %w", err)
	}
	s := &StringsFile{}
	if err := json.Unmarshal(stringsBytes, s); err != nil {
		return nil, fmt.Errorf("parse test strings: %w", err)
	}
	if err := validate(m, s); err != nil {
		return nil, err
	}
	return &Bundle{Dir: dataDir, Manifest: m, Strings: s}, nil
}

func validate(m *Manifest, s *StringsFile) error {
	fontIDs := map[string]bool{}
	for _, font := range m.Fonts {
		if font.ID == "" || font.Name == "" || font.File == "" {
			return fmt.Errorf("font entry requires id, name and file: %+v", font)
		}
		if fontIDs[font.ID] {
			return fmt.Errorf("duplicate font id %q", font.ID)
		}
		fontIDs[font.ID] = true
	}
	langIDs := map[string]bool{}
	for _, lang := range s.Languages {
		if lang.ID == "" || lang.Label == "" {
			return fmt.Errorf("language entry requires id and label: %+v", lang)
		}
		if langIDs[lang.ID] {
			return fmt.Errorf("duplicate language id %q", lang.ID)
		}
		langIDs[lang.ID] = true
		if len(lang.CandidateIDs) == 0 {
			return fmt.Errorf("language %q has no candidate fonts", lang.ID)
		}
		for _, id := range lang.CandidateIDs {
			if !fontIDs[id] {
				return fmt.Errorf("language %q references unknown font %q", lang.ID, id)
			}
		}
	}
	return nil
}

func (m *Manifest) Font(id string) (Font, bool) {
	for _, font := range m.Fonts {
		if font.ID == id {
			return font, true
		}
	}
	return Font{}, false
}

func (m *Manifest) FontPath(font Font) string {
	if filepath.IsAbs(font.File) {
		return font.File
	}
	root := m.FontRoot
	if root == "" {
		root = "fonts"
	}
	return filepath.Join(m.Dir, root, filepath.FromSlash(font.File))
}

func (s *StringsFile) Language(id string) (Language, bool) {
	for _, lang := range s.Languages {
		if lang.ID == id {
			return lang, true
		}
	}
	return Language{}, false
}
