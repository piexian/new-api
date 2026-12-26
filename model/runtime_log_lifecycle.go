package model

import (
	"context"
	"os"
	"strings"
	"sync"
)

var runtimeLogState struct {
	sync.RWMutex
	store *RuntimeLogStore
}

func InitRuntimeLogStore(ctx context.Context) (*RuntimeLogStore, error) {
	if strings.TrimSpace(os.Getenv("RUNTIME_LOG_SQL_DSN")) == "" {
		return nil, nil
	}
	store, err := OpenRuntimeLogStore(ctx)
	if err != nil {
		return nil, err
	}
	runtimeLogState.Lock()
	runtimeLogState.store = store
	runtimeLogState.Unlock()
	return store, nil
}

func GetRuntimeLogStore() *RuntimeLogStore {
	runtimeLogState.RLock()
	defer runtimeLogState.RUnlock()
	return runtimeLogState.store
}

func CloseRuntimeLogStore() error {
	runtimeLogState.Lock()
	store := runtimeLogState.store
	runtimeLogState.store = nil
	runtimeLogState.Unlock()
	if store == nil {
		return nil
	}
	return store.Close()
}
