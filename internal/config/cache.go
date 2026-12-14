package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// UnmarshalYAML 解析缓存设置，并兼容旧版写法。
//
// 旧版把有效期直接写在 cache 下（如 image_ttl、alist_ttl）。这些配置项仍然生效，
// 同时会记入 Warnings，提示改用新的写法；新旧写法同时出现时以新写法为准，
// 同一项缓存的几个旧键同时出现时以列表中靠前的为准。
func (s *CacheSetting) UnmarshalYAML(value *yaml.Node) error {
	// 定义一个同名结构的别名类型，避免解码时递归调用本方法
	type cacheSetting CacheSetting

	var setting cacheSetting
	if err := value.Decode(&setting); err != nil {
		return err
	}
	*s = CacheSetting(setting)

	for _, legacy := range []struct {
		key  string
		name string
		item *CacheItemSetting
	}{
		{"http_strm_ttl", "http_strm", &s.HTTPStrm},
		{"alist_api_ttl", "alist_api", &s.AlistAPI},
		{"alist_ttl", "alist_api", &s.AlistAPI},
		{"image_ttl", "image", &s.Image},
		{"subtitle_ttl", "subtitle", &s.Subtitle},
	} {
		ttl, found := mappingValue(value, legacy.key)
		if !found {
			continue
		}
		if legacy.item.TTL == 0 {
			if err := ttl.Decode(&legacy.item.TTL); err != nil {
				return err
			}
		}
		Warnings = append(Warnings, fmt.Sprintf("配置项 cache.%s 已弃用，请改为 cache.%s.ttl", legacy.key, legacy.name))
	}
	return nil
}

// mappingValue 返回 mapping 中 key 对应的值节点；mapping 不是映射或没有这个键时返回 false
func mappingValue(mapping *yaml.Node, key string) (*yaml.Node, bool) {
	if mapping.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1], true
		}
	}
	return nil, false
}
