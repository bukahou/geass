package verification

import (
	"context"
	"sync"
	"time"
)

// MemoryStore 是 Store 的内存实现, 开发期 / 单节点使用。
//
// 限制:
//   - 进程重启数据丢失
//   - 跨服务实例不共享 (多副本部署不可用)
//   - 不适合生产 (生产用 RedisStore)
//
// 实现细节:
//   - 后台 goroutine 定时清理过期项 (避免内存无限增长)
//   - sync.RWMutex 保护 map (读多写少)
type MemoryStore struct {
	mu       sync.RWMutex
	items    map[string]memoryEntry
	stopCh   chan struct{}
	stopOnce sync.Once
}

type memoryEntry struct {
	data      Data
	expiresAt time.Time
}

// NewMemoryStore 启动一个后台 sweeper 定时清理过期 token。
// 调用方需要 Close 才能停止 sweeper goroutine。
func NewMemoryStore() *MemoryStore {
	s := &MemoryStore{
		items:  make(map[string]memoryEntry),
		stopCh: make(chan struct{}),
	}
	go s.sweep(time.Minute)
	return s
}

func (s *MemoryStore) Set(_ context.Context, token string, data Data, ttl time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items[token] = memoryEntry{
		data:      data,
		expiresAt: time.Now().Add(ttl),
	}
	return nil
}

func (s *MemoryStore) Get(_ context.Context, token string) (*Data, error) {
	s.mu.RLock()
	entry, ok := s.items[token]
	s.mu.RUnlock()

	if !ok {
		return nil, ErrNotFound
	}
	if time.Now().After(entry.expiresAt) {
		// 过期, 顺手删除
		s.mu.Lock()
		delete(s.items, token)
		s.mu.Unlock()
		return nil, ErrNotFound
	}
	return &entry.data, nil
}

func (s *MemoryStore) Delete(_ context.Context, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, token)
	return nil
}

// Close 停止后台 sweeper goroutine。
func (s *MemoryStore) Close() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
}

// sweep 定时清理过期项。
func (s *MemoryStore) sweep(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.stopCh:
			return
		case now := <-ticker.C:
			s.mu.Lock()
			for k, v := range s.items {
				if now.After(v.expiresAt) {
					delete(s.items, k)
				}
			}
			s.mu.Unlock()
		}
	}
}
