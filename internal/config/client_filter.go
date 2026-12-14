package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// UnmarshalYAML 解析客户端过滤设置，并兼容旧版写法。
//
// 2025-10 之前的键名是 Enable、Mode、ClientList，并且不区分大小写，这些写法仍然有效。
func (s *ClientFilterSetting) UnmarshalYAML(value *yaml.Node) error {
	// 定义一个同名结构的别名类型，避免解码时递归调用本方法
	type clientFilterSetting ClientFilterSetting

	var setting clientFilterSetting
	if err := value.Decode(&setting); err != nil {
		return err
	}
	*s = ClientFilterSetting(setting)

	if value.Kind != yaml.MappingNode {
		return nil
	}
	// 按现行键名解码之后，再不区分大小写匹配一次，补上写作 Enable、ClientList 等旧键名的值
	for i := 0; i+1 < len(value.Content); i += 2 {
		item := value.Content[i+1]
		var err error
		switch strings.ToLower(value.Content[i].Value) {
		case "enable":
			err = item.Decode(&s.Enable)
		case "mode":
			err = item.Decode(&s.Mode)
		case "clientlist", "list":
			err = item.Decode(&s.ClientList)
		default:
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// applyLegacyClientFilter 兼容客户端过滤器在顶层的旧版写法：2025-10 之前的 ClientFilter，以及容易误写的 client_filter。
//
// 这些写法读取后仍然生效，同时记入 Warnings；它们与现行的 client 同时出现时以 client 为准。
func (s *Setting) applyLegacyClientFilter(root *yaml.Node) error {
	if root.Kind != yaml.MappingNode {
		return nil
	}
	_, hasCurrent := mappingValue(root, "client")
	for i := 0; i+1 < len(root.Content); i += 2 {
		key := root.Content[i]
		if !isLegacyClientFilter(key.Value) {
			continue
		}
		if !hasCurrent {
			if err := root.Content[i+1].Decode(&s.ClientFilter); err != nil {
				return err
			}
		}
		Warnings = append(Warnings, fmt.Sprintf("配置项 %s 已弃用，请改为 client", key.Value))
		return nil
	}
	return nil
}

// isLegacyClientFilter 报告 key 是否是客户端过滤器的旧版写法：不区分大小写的 ClientFilter，或 client_filter
func isLegacyClientFilter(key string) bool {
	name := strings.ReplaceAll(strings.ToLower(key), "_", "")
	return name == "clientfilter"
}
