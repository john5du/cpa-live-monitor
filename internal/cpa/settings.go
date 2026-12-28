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
	"github.com/john5du/cpa-live-monitor/internal/pricefeed"
)

const (
	defaultSettingsFile = "plugins/live-monitor/settings.json"
	legacySettingsFile  = "live-monitor-settings.json"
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

// 旧版默认文件位于工作目录。仅在新位置没有文件时导入，避免恢复已清空的别名。
func loadSettings(path string) (priceState, error) {
	s := priceState{file: path}
	if path == "" {
		s.file = defaultSettingsFile
		path = defaultSettingsFile
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			path = legacySettingsFile
		}
	}
	aliases, err := loadAliases(path)
	if err != nil {
		return priceState{}, err
	}
	s.aliases = aliases
	if path != s.file && len(aliases) > 0 {
		// 迁移失败时仍可使用原别名，管理页面提示检查权限并重新保存。
		s.migrationPending = writeAliases(s.file, aliases) != nil
	}
	s.cloud = loadPrices(s.file)
	return s, nil
}

func loadAliases(path string) (aliasTable, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return aliasTable{}, nil
	}
	if err != nil {
		return nil, errInvalidSettings
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSettingsBytes+1))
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
	return writePrivateFile(path, append(data, '\n'))
}

func priceCachePath(settings string) string {
	return strings.TrimSuffix(settings, ".json") + ".prices.json"
}

func loadPrices(settings string) monitor.Catalog {
	f, err := os.Open(priceCachePath(settings))
	if err != nil {
		return nil
	}
	defer f.Close()
	// 缓存缺失或损坏时仍可使用别名、自定义价和内置价。
	catalog, _ := pricefeed.DecodeCache(f)
	return catalog
}

func writePrices(settings string, catalog monitor.Catalog) error {
	data, err := pricefeed.EncodeCache(catalog)
	if err != nil {
		return err
	}
	return writePrivateFile(priceCachePath(settings), data)
}

func writePrivateFile(path string, data []byte) error {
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
