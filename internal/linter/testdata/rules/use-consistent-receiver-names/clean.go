package sample

type first struct{}

func (f first) a() {}

func (f *first) b() {}

func (first) c() {}

type second struct{}

func (s second) a() {}

func (s second) b() {}

func a(x first) {}

func b(y first) {}
