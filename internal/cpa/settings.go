package cpa

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
)

const (
	defaultSettingsFile = "live-monitor-settings.json"
	maxSettingsBytes    = 64 << 10
	maxAliases          = 256
	settingsVersion     = 1
)

var errInvalidSettings = errors.New("设置无效")

type settingsFile struct {
	Version      int               `json:"version"`
	PriceAliases map[string]string `json:"price_aliases"`
}

// 别名只影响之后的用量；保存前完整校验，避免循环或重复项进入查询热路径。
func normalizeAliases(in map[string]string) (map[string]string, error) {
	if len(in) > maxAliases {
		return nil, errInvalidSettings
	}
	out := make(map[string]string, len(in))
	for source, target := range in {
		source, target = strings.TrimSpace(source), strings.TrimSpace(target)
		if !monitor.ValidModelName(source) || !monitor.ValidModelName(target) || source == target {
			return nil, errInvalidSettings
		}
		if _, duplicate := out[source]; duplicate {
			return nil, errInvalidSettings
		}
		out[source] = target
	}
	for start := range out {
		seen := make(map[string]bool)
		for cur := start; ; {
			if seen[cur] {
				return nil, errInvalidSettings
			}
			seen[cur] = true
			next, ok := out[cur]
			if !ok {
				break
			}
			cur = next
		}
	}
	return out, nil
}

func loadAliases(path string) (aliasTable, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return aliasTable{}, nil
	}
	if err != nil || len(data) > maxSettingsBytes {
		return nil, errInvalidSettings
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return aliasTable{}, nil
	}
	var file settingsFile
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		return nil, errInvalidSettings
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, errInvalidSettings
	}
	if file.Version != 0 && file.Version != settingsVersion {
		return nil, errInvalidSettings
	}
	aliases, err := normalizeAliases(file.PriceAliases)
	if err != nil {
		return nil, err
	}
	return aliasTable(aliases), nil
}

func writeAliases(path string, aliases map[string]string) error {
	data, err := json.MarshalIndent(settingsFile{Version: settingsVersion, PriceAliases: aliases}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".live-monitor-settings-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
