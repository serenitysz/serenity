package sample

func (s *server) restart() {}

func (server) name() string { return "" }

func (_ server) port() int { return 0 }

func connect(server string) {}

// The limit is in characters, not bytes.
func (é *server) pause() {}
