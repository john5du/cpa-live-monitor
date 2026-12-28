package pricefeed

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
)

// 只缓存筛选后的文本报价，不保存下载的原始目录或请求数据。
type cacheFile struct {
	Version int                     `json:"version"`
	Models  map[string][]cachedTier `json:"models"`
}

type cachedTier struct {
	After int64 `json:"after"`
	rates
}

func EncodeCache(catalog monitor.Catalog) ([]byte, error) {
	file := cacheFile{Version: 1, Models: make(map[string][]cachedTier, len(catalog))}
	for model, tiers := range catalog {
		for _, t := range tiers {
			file.Models[model] = append(file.Models[model], cachedTier{
				After: t.After,
				rates: rates{Input: &t.Input, Output: &t.Output, Read: t.Read, Write: t.Write},
			})
		}
	}
	data, err := json.Marshal(file)
	if err != nil || len(data) > maxBytes || len(file.Models) == 0 {
		return nil, errInvalid
	}
	return data, nil
}

func DecodeCache(r io.Reader) (monitor.Catalog, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(data) > maxBytes {
		return nil, errInvalid
	}
	var file cacheFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&file) != nil || dec.Decode(&struct{}{}) != io.EOF || file.Version != 1 || len(file.Models) == 0 {
		return nil, errInvalid
	}
	catalog := make(monitor.Catalog, len(file.Models))
	for model, tiers := range file.Models {
		if !monitor.ValidModelName(model) || model != strings.ToLower(model) || len(tiers) == 0 || tiers[0].After != 0 {
			return nil, errInvalid
		}
		for i, t := range tiers {
			price, ok := t.rates.tier(t.After)
			if !ok || i > 0 && t.After <= tiers[i-1].After {
				return nil, errInvalid
			}
			catalog[model] = append(catalog[model], price)
		}
	}
	return catalog, nil
}
