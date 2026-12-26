package sample

func GetName() string { return "" }

func (c *cache) Get(key string) (int, error) { return c.items[key], nil }

func GetLast() (err error, value int) { return nil, 0 }

func getReady() {}

func Reset() {}

func Forget() error { return nil }

// Get is not a word of these names.
func Getaway() {}

func Getúlio() {}
