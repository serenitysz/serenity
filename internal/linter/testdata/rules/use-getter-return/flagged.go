package sample

import "context"

type cache struct{ items map[string]int }

func GetReady() {} // want `function "GetReady" is named like a getter and should return at least one non-error value`

func getReady(a, b int) {} // want `function "getReady" is named like a getter and should return at least one non-error value`

func (c *cache) GetAll() error { return nil } // want `function "GetAll" is named like a getter and should return at least one non-error value`

func GetTwice() (first, second error) { return nil, nil } // want `function "GetTwice" is named like a getter and should return at least one non-error value`

func Get() {} // want `function "Get" is named like a getter and should return at least one non-error value`

func Get2() {} // want `function "Get2" is named like a getter and should return at least one non-error value`

func GetÉpoca() {} // want `function "GetÉpoca" is named like a getter and should return at least one non-error value`

func (c *cache) GetFrom(src string, limits ...int) {} // want `function "GetFrom" is named like a getter and should return at least one non-error value`

func (c *cache) get(key string) (err error) { return nil } // want `function "get" is named like a getter and should return at least one non-error value`

// want `function "GetByID" is named like a getter and should return at least one non-error value`
func GetByID(ctx context.Context, id string) error { return nil }
