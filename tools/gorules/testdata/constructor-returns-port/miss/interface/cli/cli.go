package cli

import "sample/infrastructure/memstore"

func Build() *memstore.MemStore { return &memstore.MemStore{} }
