package sample

import "context"

type cache struct{ items map[string]int }

func GetReady() {} // want `function "GetReady" starts with "Get" and should return at least one non-error value`

func (c *cache) GetAll() error { return nil } // want `function "GetAll" starts with "Get" and should return at least one non-error value`

func GetTwice() (first, second error) { return nil, nil } // want `function "GetTwice" starts with "Get" and should return at least one non-error value`

func Get() {} // want `function "Get" starts with "Get" and should return at least one non-error value`

func Get2() {} // want `function "Get2" starts with "Get" and should return at least one non-error value`

func GetÉpoca() {} // want `function "GetÉpoca" starts with "Get" and should return at least one non-error value`

// want `function "GetByID" starts with "Get" and should return at least one non-error value`
func GetByID(ctx context.Context, id string) error { return nil }
