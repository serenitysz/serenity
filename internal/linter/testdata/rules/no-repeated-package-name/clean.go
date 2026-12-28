package user

type Username string

type userStore struct{}

type Store struct{ UserName string }

func Users() []User { return nil }

func NewUser() *User { return nil }

func (s *Store) UserByName(name string) *User { return nil }

func find() {
	type UserKey struct{}
}

const UserLimit = 10
