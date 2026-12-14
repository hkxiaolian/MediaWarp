package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// parseCacheSettings 解析一段配置，返回其中的缓存设置和产生的警告
func parseCacheSettings(t *testing.T, document string) (CacheSetting, []string) {
	t.Helper()
	Warnings = nil
	var setting struct {
		Cache CacheSetting `yaml:"cache"`
	}
	if err := yaml.Unmarshal([]byte(document), &setting); err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	return setting.Cache, Warnings
}

// TestCacheSettingLegacyTTL 验证旧版直接写在 cache 下的有效期仍然生效，新旧写法同时出现时以新写法为准
func TestCacheSettingLegacyTTL(t *testing.T) {
	testCases := map[string]struct {
		document    string
		want        CacheSetting
		wantWarning int
	}{
		"只有旧写法": {
			document: "cache:\n  enable: true\n  http_strm_ttl: 1m\n  alist_api_ttl: 10m\n  image_ttl: 30s\n  subtitle_ttl: 2h\n",
			want: CacheSetting{
				Enable:   true,
				HTTPStrm: CacheItemSetting{TTL: time.Minute},
				AlistAPI: CacheItemSetting{TTL: 10 * time.Minute},
				Image:    CacheItemSetting{TTL: 30 * time.Second},
				Subtitle: CacheItemSetting{TTL: 2 * time.Hour},
			},
			wantWarning: 4,
		},
		"只有最早的 alist_ttl": {
			document:    "cache:\n  alist_ttl: 10m\n",
			want:        CacheSetting{AlistAPI: CacheItemSetting{TTL: 10 * time.Minute}},
			wantWarning: 1,
		},
		"同一项缓存的两个旧键同时出现": {
			document:    "cache:\n  alist_api_ttl: 4m\n  alist_ttl: 9m\n",
			want:        CacheSetting{AlistAPI: CacheItemSetting{TTL: 4 * time.Minute}},
			wantWarning: 2,
		},
		"新旧写法同时出现": {
			document:    "cache:\n  image:\n    ttl: 5m\n    size: 32\n  image_ttl: 30s\n",
			want:        CacheSetting{Image: CacheItemSetting{TTL: 5 * time.Minute, Size: 32}},
			wantWarning: 1,
		},
		"只有新写法": {
			document:    "cache:\n  image:\n    ttl: 5m\n    size: 32\n",
			want:        CacheSetting{Image: CacheItemSetting{TTL: 5 * time.Minute, Size: 32}},
			wantWarning: 0,
		},
		"缓存设置留空": {
			document:    "cache:\n",
			want:        CacheSetting{},
			wantWarning: 0,
		},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			got, warnings := parseCacheSettings(t, testCase.document)
			if got != testCase.want {
				t.Errorf("缓存设置为 %+v, 期望 %+v", got, testCase.want)
			}
			if len(warnings) != testCase.wantWarning {
				t.Errorf("产生 %d 条警告, 期望 %d 条: %v", len(warnings), testCase.wantWarning, warnings)
			}
		})
	}
}

// TestCacheSettingLegacyWarning 验证警告会指出配置项的新写法
func TestCacheSettingLegacyWarning(t *testing.T) {
	_, warnings := parseCacheSettings(t, "cache:\n  image_ttl: 1m\n")

	want := []string{"配置项 cache.image_ttl 已弃用，请改为 cache.image.ttl"}
	if len(warnings) != 1 || warnings[0] != want[0] {
		t.Errorf("警告为 %v, 期望 %v", warnings, want)
	}
}

// TestCacheSettingRejectsInvalidLegacyTTL 验证旧写法的有效期格式错误时仍然报错，而不是被忽略
func TestCacheSettingRejectsInvalidLegacyTTL(t *testing.T) {
	var setting struct {
		Cache CacheSetting `yaml:"cache"`
	}
	if err := yaml.Unmarshal([]byte("cache:\n  image_ttl: abc\n"), &setting); err == nil {
		t.Error("有效期格式错误时应当解析失败")
	}
}

// TestLoadConfigLegacyCacheSettings 验证从配置文件加载时，旧写法的有效期同样生效并产生警告
func TestLoadConfigLegacyCacheSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	document := "port: 9000\ncache:\n  enable: true\n  http_strm_ttl: 1m\n  image_ttl: 1m\n  subtitle_ttl: 2h\n"
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}

	Warnings = []string{"上一次加载留下的警告"}
	if err := loadConfig(path); err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	want := CacheSetting{
		Enable:   true,
		HTTPStrm: CacheItemSetting{TTL: time.Minute},
		Image:    CacheItemSetting{TTL: time.Minute},
		Subtitle: CacheItemSetting{TTL: 2 * time.Hour},
	}
	if Cache != want {
		t.Errorf("缓存设置为 %+v, 期望 %+v", Cache, want)
	}
	if len(Warnings) != 3 {
		t.Errorf("产生 %d 条警告, 期望 3 条: %v", len(Warnings), Warnings)
	}
}
