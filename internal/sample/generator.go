package sample

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"time"
)

// rng is a small deterministic LCG so identical seeds always produce the
// identical sample stream across runs and platforms.
type rng struct {
	state uint64
}

func newRNG(seed int64) *rng {
	if seed == 0 {
		seed = 1
	}
	return &rng{state: uint64(seed)}
}

func (r *rng) next() float64 {
	r.state = (r.state*6364136223846793005 + 1442695) & 0x7fffffffffffffff
	return float64(r.state) / float64(0x7fffffffffffffff)
}

func (r *rng) intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.next() * float64(n))
}

type template struct {
	cause         string
	tag           string
	selector      string
	containerID   string
	containerPath string
	dx            float64
	dy            float64
}

var templates = []template{
	{CauseInsertion, "div", "main > section#feed > article.banner:nth-child(1)", "feed", "main > section#feed", 0, 148},
	{CauseInsertion, "p", "aside#rail > div.promo:nth-child(2)", "rail", "aside#rail", 0, 72},
	{CauseFont, "h1", "header > h1.title", "header", "header", 2, 11},
	{CauseFont, "span", "article.post:nth-child(3) > span.lead", "feed", "main > section#feed", -1, 9},
	{CauseImage, "img", "figure.card:nth-child(2) > img.cover", "gallery", "main > section#gallery", 0, 96},
	{CauseImage, "img", "figure.hero > img.hero-media", "hero", "main > section#hero", 0, 184},
	{CauseUnknown, "div", "div#dynamic-region > div.slot:nth-child(4)", "dynamic-region", "main > div#dynamic-region", 6, 34},
}

// Generate produces a deterministic payload for the given seed. generatedAt is
// fixed into the metadata so checksum comparison is stable for the same input.
func Generate(seed int64, count int, generatedAt time.Time) Payload {
	if count <= 0 {
		count = 12
	}
	r := newRNG(seed)
	base := generatedAt.UTC().Truncate(time.Second)
	records := make([]Record, 0, count)

	for i := 0; i < count; i++ {
		tpl := templates[r.intn(len(templates))]
		jitterX := float64(r.intn(7) - 3)
		jitterY := float64(r.intn(5))
		fromX := float64(24 + r.intn(220))
		fromY := float64(40 + i*36 + r.intn(20))
		dx := tpl.dx + jitterX
		dy := tpl.dy + jitterY
		score := round3(math.Abs(dx)*0.0008 + math.Abs(dy)*0.0025)

		records = append(records, Record{
			ID:             fmt.Sprintf("sample-%d-%03d", seed, i+1),
			SessionID:      fmt.Sprintf("sample-session-%d", seed),
			Version:        SchemaVersion,
			OccurredAt:     base.Add(time.Duration(i*137) * time.Millisecond).Format(time.RFC3339Nano),
			Cause:          tpl.cause,
			TargetID:       fmt.Sprintf("target-%03d", i+1),
			TargetTag:      tpl.tag,
			Selector:       tpl.selector,
			ContainerID:    tpl.containerID,
			ContainerPath:  tpl.containerPath,
			FromX:          round2(fromX),
			FromY:          round2(fromY),
			ToX:            round2(fromX + dx),
			ToY:            round2(fromY + dy),
			DeltaX:         round2(dx),
			DeltaY:         round2(dy),
			Score:          score,
			HadRecentInput: false,
			Source:         "go-proxy-sample",
		})
	}

	md := Metadata{
		SchemaVersion: SchemaVersion,
		Generator:     generatorName,
		GeneratedAt:   base.Format(time.RFC3339),
		Seed:          seed,
		Count:         len(records),
		Causes:        append([]string(nil), knownCauses...),
		Checksum:      Checksum(records),
	}
	return Payload{Metadata: md, Records: records}
}

// Checksum folds the stable identity fields of every record into a SHA-256
// digest. It excludes OccurredAt so re-generated payloads with the same seed
// remain comparable.
func Checksum(records []Record) string {
	h := sha256.New()
	for _, rec := range records {
		fmt.Fprintf(h, "%s|%s|%s|%s|%.2f|%.2f|%.4f\n",
			rec.ID, rec.Cause, rec.Selector, rec.ContainerID,
			rec.DeltaX, rec.DeltaY, rec.Score)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}
