package sample

type cache struct{ items map[string]int }

func GetReady() {} // want `function "GetReady" starts with "Get" and should return at least one non-error value`

func (c *cache) GetAll() error { return nil } // want `function "GetAll" starts with "Get" and should return at least one non-error value`

func GetTwice() (first, second error) { return nil, nil } // want `function "GetTwice" starts with "Get" and should return at least one non-error value`
