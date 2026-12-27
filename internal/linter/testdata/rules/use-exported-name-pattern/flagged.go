package sample

const Max_Size = 10 // want `exported const "Max_Size" does not match the configured naming pattern`

var Default_Name, Größe = "", 1 // want `exported var "Default_Name" does not match the configured naming pattern` `exported var "Größe" does not match the configured naming pattern`

type User_Info struct { // want `exported type "User_Info" does not match the configured naming pattern`
	First_Name, Email string // want `exported field "First_Name" does not match the configured naming pattern`
}

type Store interface {
	Load_All() error // want `exported method "Load_All" does not match the configured naming pattern`
}

func New_User() *User_Info { return nil } // want `exported function "New_User" does not match the configured naming pattern`

func (u *User_Info) Full_Name() string { return "" } // want `exported function "Full_Name" does not match the configured naming pattern`

// go test only runs these from a _test.go file.
func TestUser_Name() {} // want `exported function "TestUser_Name" does not match the configured naming pattern`
