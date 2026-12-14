package cache

import (
	"bytes"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/allegro/bigcache/v3"
)

func newTestCache(t *testing.T, maxSizeMB int) *Cache {
	t.Helper()
	testCache, err := New(10*time.Minute, maxSizeMB)
	if err != nil {
		t.Fatalf("创建缓存失败: %v", err)
	}
	return testCache
}

// TestNewDoesNotPreallocateMemory 验证创建缓存池不会预先占用大量内存。
func TestNewDoesNotPreallocateMemory(t *testing.T) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	pools := make([]*Cache, 4)
	for i := range pools {
		pools[i] = newTestCache(t, 0)
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	allocated := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	runtime.KeepAlive(pools)

	const limit = 8 << 20
	if allocated > limit {
		t.Errorf("创建 4 个缓存池分配了 %d 字节内存，超过 %d 字节", allocated, limit)
	}
}

// TestMaxSize 验证单条上限由容量上限算出：每个分片占容量上限的 shards 分之一，单条记录占分片的一半。
func TestMaxSize(t *testing.T) {
	testCases := map[string]struct {
		maxSizeMB int
		want      int
	}{
		"default": {0, ((DefaultMaxSizeMB << 20) / shards / 2) - entryOverhead},
		"1 MB":    {1, ((1 << 20) / shards / 2) - entryOverhead},
		"8 MB":    {8, ((8 << 20) / shards / 2) - entryOverhead},
	}
	for name, testCase := range testCases {
		if got := newTestCache(t, testCase.maxSizeMB).MaxEntrySize(); got != testCase.want {
			t.Errorf("%s: 单条上限为 %d 字节, 期望 %d 字节", name, got, testCase.want)
		}
	}
}

// TestSetSkipsOversizedEntries 验证键和值合计超过单条上限的记录不会被缓存，也不会报错。
func TestSetSkipsOversizedEntries(t *testing.T) {
	testCache := newTestCache(t, 1)

	// 刚好达到上限的记录可以被缓存
	fits := "fits"
	if stored, err := testCache.Set(fits, make([]byte, testCache.MaxEntrySize()-len(fits))); err != nil || !stored {
		t.Fatalf("写入单条上限以内的记录失败: %v", err)
	}
	if _, err := testCache.Get(fits); err != nil {
		t.Errorf("单条上限以内的记录应被缓存: %v", err)
	}

	// 多出一个字节就不再被缓存
	tooLarge := "too-large"
	if stored, err := testCache.Set(tooLarge, make([]byte, testCache.MaxEntrySize()-len(tooLarge)+1)); err != nil || stored {
		t.Fatalf("超过单条上限的记录不应被写入, 也不应报错 (已写入: %t): %v", stored, err)
	}
	if _, err := testCache.Get(tooLarge); err != bigcache.ErrEntryNotFound {
		t.Errorf("超过单条上限的记录不应被缓存, 实际错误: %v", err)
	}
}

// TestSetAtLimitAfterShardGrows 验证分片扩容之后，达到单条上限的记录仍然能写入。
func TestSetAtLimitAfterShardGrows(t *testing.T) {
	testCache := newTestCache(t, 1)

	// 写入足量的小记录，让每个分片都扩容到容量上限
	small := bytes.Repeat([]byte("a"), 16<<10)
	for i := range 2000 {
		if _, err := testCache.Set(strconv.Itoa(i), small); err != nil {
			t.Fatalf("写入第 %d 个小记录失败: %v", i, err)
		}
	}

	entry := make([]byte, testCache.MaxEntrySize())
	for i := range 40 {
		key := "key-" + strconv.Itoa(i)
		if stored, err := testCache.Set(key, entry[:testCache.MaxEntrySize()-len(key)]); err != nil || !stored {
			t.Fatalf("分片扩容后写入达到单条上限的记录失败: %v", err)
		}
	}
	if _, err := testCache.Get("key-39"); err != nil {
		t.Errorf("最后写入的记录应被缓存: %v", err)
	}
}

// TestSetEvictsOldestWhenFull 验证写入超过容量上限后，最早的值被淘汰，存活的值不超过容量。
func TestSetEvictsOldestWhenFull(t *testing.T) {
	testCache := newTestCache(t, 1)            // 每个分片 128 KB
	value := bytes.Repeat([]byte("a"), 48<<10) // 连同头部，每个分片最多放得下两个值

	// 写入的数据总量远超容量上限
	const count = 320
	for i := range count {
		if _, err := testCache.Set(strconv.Itoa(i), value); err != nil {
			t.Fatalf("写入第 %d 个值失败: %v", i, err)
		}
	}

	present := 0
	for i := range count {
		if _, err := testCache.Get(strconv.Itoa(i)); err == nil {
			present++
		}
	}
	if present > shards*2 {
		t.Errorf("容量上限内最多保留 %d 个值, 实际保留了 %d 个", shards*2, present)
	}
	if _, err := testCache.Get(strconv.Itoa(count - 1)); err != nil {
		t.Errorf("最新的值应被保留: %v", err)
	}
}

// TestSetAndGetRoundTrip 验证写入的值能原样读回，二进制内容和带特殊字符的键也一样。
func TestSetAndGetRoundTrip(t *testing.T) {
	testCache := newTestCache(t, 1)
	entries := map[string][]byte{
		"/Items/1/Images/Primary?maxWidth=400&tag=abc": {0x00, 0xff, 0x0a, 0x0d, '{', '}', '"'},
		"/Videos/1/字幕/Stream.ass?x=a b":                []byte("文本内容"),
		"":                                             {},
	}
	for key, want := range entries {
		if _, err := testCache.Set(key, want); err != nil {
			t.Fatalf("写入 %q 失败: %v", key, err)
		}
		got, err := testCache.Get(key)
		if err != nil {
			t.Errorf("读取 %q 失败: %v", key, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("读取 %q 得到 %v, 期望 %v", key, got, want)
		}
	}
}
