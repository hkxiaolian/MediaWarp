package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// TestExampleConfigLoads 验证示例配置文件能解析为 Setting，各项缓存设置都能读到，且不含已弃用的配置项
func TestExampleConfigLoads(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "config.yaml.example"))
	if err != nil {
		t.Fatalf("读取示例配置失败: %v", err)
	}

	Warnings = nil
	var setting Setting
	if err := yaml.Unmarshal(data, &setting); err != nil {
		t.Fatalf("解析示例配置失败: %v", err)
	}

	want := CacheSetting{
		Enable:   true,
		HTTPStrm: CacheItemSetting{TTL: time.Minute, Size: 64},
		AlistAPI: CacheItemSetting{TTL: 10 * time.Minute, Size: 64},
		Image:    CacheItemSetting{TTL: 10 * time.Minute, Size: 64},
		Subtitle: CacheItemSetting{TTL: 2 * time.Hour, Size: 64},
	}
	if setting.Cache != want {
		t.Errorf("缓存设置为 %+v, 期望 %+v", setting.Cache, want)
	}
	if len(Warnings) != 0 {
		t.Errorf("示例配置不应包含已弃用的配置项, 实际产生警告: %v", Warnings)
	}
}
