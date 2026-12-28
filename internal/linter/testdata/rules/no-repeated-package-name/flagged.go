package user

type UserStore struct{} // want `other packages will write user.UserStore, which repeats itself; call it "Store"`

type (
	User   struct{}
	USERId int // want `other packages will write user.USERId, which repeats itself; call it "Id"`
)

func UserByID(id int) *User { return nil } // want `other packages will write user.UserByID, which repeats itself; call it "ByID"`

func User_count() int { return 0 } // want `other packages will write user.User_count, which repeats itself; call it "Count"`
