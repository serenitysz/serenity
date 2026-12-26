package sample

type server struct{}

func (srv *server) start() {} // want `receiver name "srv" in method "start" exceeds the configured limit of 1 characters`

func (sv server) stop() {} // want `receiver name "sv" in method "stop" exceeds the configured limit of 1 characters`

func (éé *server) resume() {} // want `receiver name "éé" in method "resume" exceeds the configured limit of 1 characters`
