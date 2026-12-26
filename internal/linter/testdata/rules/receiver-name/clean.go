package sample

func (s *server) restart() {}

func (server) name() string { return "" }

func (_ server) port() int { return 0 }

func connect(server string) {}
