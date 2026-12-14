package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/AkimioJR/MediaWarp/constants"

	"gopkg.in/yaml.v3"
)

// equalClientFilter 报告两份客户端过滤设置是否相同
func equalClientFilter(a, b ClientFilterSetting) bool {
	return a.Enable == b.Enable && a.Mode == b.Mode && slices.Equal(a.ClientList, b.ClientList)
}

// parseClientFilter 解析一段配置，返回其中的客户端过滤设置和产生的警告
func parseClientFilter(t *testing.T, document string) (ClientFilterSetting, []string) {
	t.Helper()
	Warnings = nil
	var setting Setting
	if err := yaml.Unmarshal([]byte(document), &setting); err != nil {
		t.Fatalf("解析配置失败: %v", err)
	}
	return setting.ClientFilter, Warnings
}

// TestClientFilterSettingKeys 验证客户端过滤设置的现行键名、旧版键名和不区分大小写的写法都能读到
func TestClientFilterSettingKeys(t *testing.T) {
	blacklist := ClientFilterSetting{Enable: true, Mode: constants.BLACKLIST, ClientList: []string{"Fileball"}}
	whitelist := ClientFilterSetting{Enable: true, Mode: constants.WHITELIST, ClientList: []string{"Fileball"}}
	testCases := map[string]struct {
		document string
		want     ClientFilterSetting
	}{
		"现行写法": {
			document: "client:\n  enable: true\n  mode: BlackList\n  list: [Fileball]\n",
			want:     blacklist,
		},
		"键名全部大写": {
			document: "client:\n  ENABLE: true\n  MODE: BlackList\n  LIST: [Fileball]\n",
			want:     blacklist,
		},
		"2025-10 之前的键名": {
			document: "client:\n  Enable: True\n  Mode: BlackList\n  ClientList:\n    - Fileball\n",
			want:     blacklist,
		},
		"新旧键名混用": {
			document: "client:\n  enable: true\n  Mode: BlackList\n  ClientList: [Fileball, Infuse]\n",
			want:     ClientFilterSetting{Enable: true, Mode: constants.BLACKLIST, ClientList: []string{"Fileball", "Infuse"}},
		},
		"模式的值不区分大小写": {
			document: "client:\n  enable: true\n  mode: whitelist\n  list: [Fileball]\n",
			want:     whitelist,
		},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			got, _ := parseClientFilter(t, testCase.document)
			if !equalClientFilter(got, testCase.want) {
				t.Errorf("设置为 %+v, 期望 %+v", got, testCase.want)
			}
		})
	}
}

// TestClientFilterSettingRejectsInvalidValues 验证值有错误时仍然报错，而不是被忽略
func TestClientFilterSettingRejectsInvalidValues(t *testing.T) {
	testCases := map[string]string{
		"模式无法识别":    "client:\n  mode: nobody\n",
		"开关不是布尔值":   "client:\n  enable: yes/no\n",
		"名单不是列表":    "client:\n  list: Fileball\n",
		"设置不是映射":    "client: nobody\n",
		"旧键名的开关有错误": "ClientFilter:\n  Enable: maybe\n",
		"旧键名的模式有错误": "ClientFilter:\n  Mode: nobody\n",
		"键重复":       "client:\n  enable: true\n  enable: false\n",
	}
	for name, document := range testCases {
		t.Run(name, func(t *testing.T) {
			var setting Setting
			if err := yaml.Unmarshal([]byte(document), &setting); err == nil {
				t.Error("值有错误时应当解析失败")
			}
		})
	}
}

// TestSettingLegacyClientFilterSection 验证顶层的 ClientFilter、client_filter 仍然生效，与 client 同时出现时以 client 为准
func TestSettingLegacyClientFilterSection(t *testing.T) {
	legacy := ClientFilterSetting{Enable: true, Mode: constants.BLACKLIST, ClientList: []string{"Fileball"}}
	current := ClientFilterSetting{Enable: true, Mode: constants.WHITELIST, ClientList: []string{"Infuse"}}
	testCases := map[string]struct {
		document    string
		want        ClientFilterSetting
		wantWarning string // 为空表示不应产生警告
	}{
		"ClientFilter": {
			document:    "ClientFilter:\n  Enable: True\n  Mode: BlackList\n  ClientList: [Fileball]\n",
			want:        legacy,
			wantWarning: "配置项 ClientFilter 已弃用，请改为 client",
		},
		"client_filter": {
			document:    "client_filter:\n  enable: true\n  mode: BlackList\n  list: [Fileball]\n",
			want:        legacy,
			wantWarning: "配置项 client_filter 已弃用，请改为 client",
		},
		"全小写的 clientfilter": {
			document:    "clientfilter:\n  enable: true\n  mode: BlackList\n  list: [Fileball]\n",
			want:        legacy,
			wantWarning: "配置项 clientfilter 已弃用，请改为 client",
		},
		"与 client 同时出现": {
			document:    "client_filter:\n  enable: true\n  mode: BlackList\n  list: [Fileball]\nclient:\n  enable: true\n  mode: WhiteList\n  list: [Infuse]\n",
			want:        current,
			wantWarning: "配置项 client_filter 已弃用，请改为 client",
		},
		"现行写法": {
			document: "client:\n  enable: true\n  mode: WhiteList\n  list: [Infuse]\n",
			want:     current,
		},
		"没有这一段": {
			document: "port: 9000\n",
			want:     ClientFilterSetting{},
		},
	}
	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			got, warnings := parseClientFilter(t, testCase.document)
			if !equalClientFilter(got, testCase.want) {
				t.Errorf("设置为 %+v, 期望 %+v", got, testCase.want)
			}
			if testCase.wantWarning == "" {
				if len(warnings) != 0 {
					t.Errorf("不应产生警告: %v", warnings)
				}
			} else if len(warnings) != 1 || warnings[0] != testCase.wantWarning {
				t.Errorf("警告为 %v, 期望 [%s]", warnings, testCase.wantWarning)
			}
		})
	}
}

// TestLoadConfigLegacyClientFilter 验证从配置文件加载时，client_filter 写法的客户端过滤设置同样生效并产生警告
func TestLoadConfigLegacyClientFilter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	document := "port: 9000\nclient_filter:\n  enable: true\n  mode: BlackList\n  list:\n    - Fileball\n"
	if err := os.WriteFile(path, []byte(document), 0o644); err != nil {
		t.Fatalf("写入配置文件失败: %v", err)
	}

	Warnings = nil
	if err := loadConfig(path); err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}

	want := ClientFilterSetting{Enable: true, Mode: constants.BLACKLIST, ClientList: []string{"Fileball"}}
	if !equalClientFilter(ClientFilter, want) {
		t.Errorf("客户端过滤设置为 %+v, 期望 %+v", ClientFilter, want)
	}
	if len(Warnings) != 1 || Warnings[0] != "配置项 client_filter 已弃用，请改为 client" {
		t.Errorf("警告为 %v, 期望提示改用 client", Warnings)
	}
}
