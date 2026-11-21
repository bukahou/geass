package cache

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// 同一个 key 的并发未命中只回源一次, 所有请求拿到同一个结果。
func TestFetch_并发未命中只回源一次(t *testing.T) {
	c := NewNoopCache() // 永远未命中, 且并发安全
	var calls atomic.Int32
	release := make(chan struct{})
	load := func() ([]int64, error) {
		calls.Add(1)
		<-release
		return []int64{1, 2, 3}, nil
	}

	const n = 20
	var wg sync.WaitGroup
	results := make([][]int64, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := Fetch(context.Background(), c, "test:singleflight:collapse", time.Minute, load)
			if err != nil {
				t.Error(err)
			}
			results[i] = v
		}()
	}
	time.Sleep(50 * time.Millisecond) // 让 20 个请求都挂在同一次回源上
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("并发未命中应只回源 1 次, 实际 %d 次", got)
	}
	for i, r := range results {
		if len(r) != 3 {
			t.Fatalf("第 %d 个请求没拿到结果: %v", i, r)
		}
	}
}

// 共用到的那次回源因发起它的请求被取消而失败时, 自己 ctx 还在的请求单独再回源一次。
func TestFetch_别人的取消不连累自己(t *testing.T) {
	c := NewNoopCache()
	firstStarted := make(chan struct{})
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	var calls atomic.Int32

	errCh := make(chan error, 1)
	go func() {
		_, err := Fetch(firstCtx, c, "test:singleflight:cancel", time.Minute, func() ([]int64, error) {
			calls.Add(1)
			close(firstStarted)
			<-firstCtx.Done()
			return nil, firstCtx.Err()
		})
		errCh <- err
	}()
	<-firstStarted

	secondDone := make(chan []int64, 1)
	go func() {
		v, err := Fetch(context.Background(), c, "test:singleflight:cancel", time.Minute, func() ([]int64, error) {
			calls.Add(1)
			return []int64{7}, nil
		})
		if err != nil {
			t.Error(err)
		}
		secondDone <- v
	}()
	time.Sleep(50 * time.Millisecond) // 第二个请求挂到第一个的回源上
	cancelFirst()

	if err := <-errCh; err == nil {
		t.Fatal("被取消的请求应拿到错误")
	}
	select {
	case v := <-secondDone:
		if len(v) != 1 || v[0] != 7 {
			t.Fatalf("第二个请求应自己回源拿到结果, 实际 %v", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("第二个请求没有返回")
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("应回源 2 次 (共用的一次被取消 + 自己的一次), 实际 %d", got)
	}
}
