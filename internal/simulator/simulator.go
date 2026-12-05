// Package simulator produces reproducible local address samples.
//
// A sample is fully determined by (region, seed): the same pair always yields
// the same values and checksum, so results can be re-checked later. Generation
// honors ctx, so every request is independently cancelable.
package simulator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/fnv"

	"uid5-0030/internal/model"
	"uid5-0030/internal/region"
)

// DefaultSeed is used when the client omits the seed.
const DefaultSeed = "local-sample-0001"

// ErrCanceled is returned when the context is canceled before completion.
var ErrCanceled = context.Canceled

// Generate builds one deterministic sample for region using seed.
func Generate(ctx context.Context, regionCode, seed string) (model.SampleResult, error) {
	if err := ctx.Err(); err != nil {
		return model.SampleResult{Cancelled: true}, err
	}
	format, err := region.ByCode(regionCode)
	if err != nil {
		return model.SampleResult{}, err
	}
	if seed == "" {
		seed = DefaultSeed
	}

	pool := poolFor(regionCode)
	values := make(map[string]string, len(format.Fields))
	for _, field := range format.Fields {
		select {
		case <-ctx.Done():
			return model.SampleResult{Cancelled: true}, ctx.Err()
		default:
		}
		values[field.Key] = pickValue(ctx, regionCode, seed, field.Key, pool, format.Postal)
	}

	return model.SampleResult{
		Region:   regionCode,
		Seed:     seed,
		Checksum: checksum(regionCode, seed, values),
		Values:   values,
	}, nil
}

// pickValue resolves one field deterministically. Postal codes are synthesized
// from the region's postal pattern so they always pass local validation.
func pickValue(ctx context.Context, regionCode, seed, key string, pool dataPool, postal model.PostalRule) string {
	if key == postal.Key {
		return synthesizePostal(regionCode, seed, postal)
	}
	options, ok := pool[key]
	if !ok || len(options) == 0 {
		// No fake defaults: a field without source data stays empty.
		return ""
	}
	idx := stableIndex(regionCode+"|"+seed+"|"+key, len(options))
	return options[idx]
}

// stableIndex maps a string to a deterministic index in [0, length).
func stableIndex(input string, length int) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(input))
	return int(h.Sum64() % uint64(length))
}

func checksum(regionCode, seed string, values map[string]string) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s|%s|", regionCode, seed)
	for _, key := range sortedKeys(values) {
		_, _ = fmt.Fprintf(h, "%s=%s;", key, values[key])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
