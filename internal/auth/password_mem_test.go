//go:build !race

package auth

import (
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestQueue проверяет в функциях verifyPassword и createPassword (при работе одновременно) что не бдет потреблять больше памяти
func TestQueue(t *testing.T) {
	// Убираю slog на время теста
	oldSlog := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler))
	defer slog.SetDefault(oldSlog)

	// Создаю правильный пароль
	pass := "Pass@@word@@"
	passHash, err := createPassword(t.Context(), pass)
	if err != nil {
		t.Fatalf("createPassword: err: %v", err)
	}

	var wg sync.WaitGroup
	ctx := t.Context()

	// Чистим мусор
	runtime.GC()

	// Функция для замера памяти
	heapMB := func() uint64 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.Alloc / 1024 / 1024
	}
	// Макс потребление памяти
	var maxHeap atomic.Uint64
	maxHeap.Store(heapMB())
	go func() {
		for {
			select {
			// завершится в самом конце
			case <-ctx.Done():
				return
			default:
				maxHeap.Store(max(maxHeap.Load(), heapMB()))
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()

	//запускаю 200 горутин
	for range 100 {
		wg.Go(func() {
			_, err := createPassword(ctx, pass)
			if err != nil {
				t.Errorf("createPassword: err: %v", err)
			}
			return
		})
		wg.Go(func() {
			_, err := verifyPassword(ctx, passHash, pass)
			if err != nil {
				t.Errorf("createPassword: err: %v", err)
			}
			return
		})
	}

	wg.Wait()

	// Проверяю сколько из них завершились по контексту
	if maxHeap.Load() > 100 {
		t.Fatalf("Потребление памяти: %d", maxHeap.Load())
	}
	t.Logf("Потребление памяти: %d", maxHeap.Load())
}
