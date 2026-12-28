package sample

type store struct{ name string }

func (s *store) Name() string { return s.name }

func (store) Kind() string { return "store" }

func (thisOne *store) Copy() store { return *thisOne }

func compare(this, self store) bool { return this == self }

func (me store) rename(_ string) {}
