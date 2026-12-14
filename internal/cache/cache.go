// Package cache 提供带容量上限的内存缓存池。
package cache

import (
	"context"
	"time"

	"github.com/allegro/bigcache/v3"
)

const (
	// DefaultMaxSizeMB 是未指定容量上限时使用的默认值，单位 MB。
	DefaultMaxSizeMB = 64

	// shards 是缓存池的分片数。容量上限平均分到各个分片，分片越少，单个可缓存的记录就越大。
	shards = 8

	// entryOverhead 是 bigcache 为每条记录额外占用的字节数上限：
	// 18 字节的头部，加上队列中不超过 5 字节的长度前缀。
	entryOverhead = 32
)

// Cache 是带过期时间和容量上限的内存缓存。
//
// 容量只按整 MB 计算并平均分到各个分片，超过半个分片的记录不会被缓存。
// 缓存占用的内存只增不减，但不会超过容量上限。
type Cache struct {
	pool *bigcache.BigCache

	// maxEntrySize 是单条记录（键和值合计）可被缓存的最大字节数。
	maxEntrySize int
}

// New 创建缓存池。maxSizeMB 是容量上限，单位 MB，小于等于 0 时使用 DefaultMaxSizeMB。
func New(ttl time.Duration, maxSizeMB int) (*Cache, error) {
	if maxSizeMB <= 0 {
		maxSizeMB = DefaultMaxSizeMB
	}
	cfg := bigcache.DefaultConfig(ttl)
	// 默认配置按 60 万条记录预先分配内存，每个缓存池一创建就占用约 300 MB，且容量没有上限。
	// 这里改为从很小的空间开始按需增长，由容量上限约束内存占用。
	cfg.Shards = shards
	cfg.MaxEntriesInWindow = 1024
	cfg.HardMaxCacheSize = maxSizeMB
	cfg.Verbose = false
	// 清理间隔保持默认的 1 秒，不要调大：bigcache 读取时不检查过期，过期的记录只靠定时清理移除。
	pool, err := bigcache.New(context.Background(), cfg)
	if err != nil {
		return nil, err
	}

	// 单条记录最多占半个分片。bigcache 只在“当前容量 + 记录大小”小于分片上限时才扩容，
	// 更大的记录在分片扩容之后可能永远写不进去。
	shardSize := (maxSizeMB << 20) / shards
	return &Cache{pool: pool, maxEntrySize: shardSize/2 - entryOverhead}, nil
}

// Get 返回 key 对应的值，值不存在时返回 bigcache.ErrEntryNotFound。
func (c *Cache) Get(key string) ([]byte, error) {
	return c.pool.Get(key)
}

// MaxEntrySize 返回单条记录可被缓存的最大字节数，键和值合计。
func (c *Cache) MaxEntrySize() int {
	return c.maxEntrySize
}

// Set 写入 key 对应的值，返回是否写入了缓存。
// 键和值合计超过 MaxEntrySize 的记录放不进一个分片，不会被写入，也不返回错误。
func (c *Cache) Set(key string, entry []byte) (stored bool, err error) {
	if len(key)+len(entry) > c.maxEntrySize {
		return false, nil
	}
	return true, c.pool.Set(key, entry)
}
