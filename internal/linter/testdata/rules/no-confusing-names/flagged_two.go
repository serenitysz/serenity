package sample

func openfile() {} // want `"openfile" and "openFile" differ only in capital letters; give one of them another name`

type server struct{}

func (server) ServeHTTP() {}

func (s *server) ServeHttp() {} // want `"ServeHttp" and "ServeHTTP" differ only in capital letters; give one of them another name`

func (f *file) Opendir() {}
