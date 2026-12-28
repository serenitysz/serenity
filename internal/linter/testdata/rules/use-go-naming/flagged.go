package sample

const MAX_RETRIES = 3 // want `name "MAX_RETRIES" should be "MaxRetries"`

const (
	HTTP_STATUS = 1 // want `name "HTTP_STATUS" should be "HttpStatus"`
	kMax_Size   = 2 // want `name "kMax_Size" should be "kMaxSize"`
)

type user_store struct { // want `name "user_store" should be "userStore"`
	first_name string // want `name "first_name" should be "firstName"`
	User_id    int    // want `name "User_id" should be "UserId"`
}

func (s user_store) get_name(in_order bool) (last_error error) { // want `name "get_name" should be "getName"` `name "in_order" should be "inOrder"` `name "last_error" should be "lastError"`
	user_ids, b__c := 1, 2 // want `name "user_ids" should be "userIds"` `name "b__c" should be "bC"`

	for row_id := range user_ids { // want `name "row_id" should be "rowId"`
		println(row_id, b__c)
	}

	return nil
}

var (
	a_            int // want `name "a_" should be "a"`
	_private_name int // want `name "_private_name" should be "_privateName"`
	api_url       int // want `name "api_url" should be "apiUrl"`
	version_1_2   int // want `name "version_1_2" should be "version1_2"`
	été_àbord     int // want `name "été_àbord" should be "étéÀbord"`
	trailing_     int // want `name "trailing_" should be "trailing"`
)

type lister interface {
	List(order_by string) // want `name "order_by" should be "orderBy"`
}

func generic[key_type any](k key_type) {} // want `name "key_type" should be "keyType"`

// What only a function sees starts in lower case.
func (THE_STORE *user_store) retry(MAX_RETRIES int, each func(ROW_ID int)) (LAST_ERROR error) { // want `name "THE_STORE" should be "theStore"` `name "MAX_RETRIES" should be "maxRetries"` `name "ROW_ID" should be "rowId"` `name "LAST_ERROR" should be "lastError"`
	const MAX_SIZE = 4 // want `name "MAX_SIZE" should be "maxSize"`

	var User_Name string // want `name "User_Name" should be "userName"`

	type USER_ROW struct { // want `name "USER_ROW" should be "UserRow"`
		FIRST_NAME string // want `name "FIRST_NAME" should be "FirstName"`
	}

	for A_ROW := range []USER_ROW{} { // want `name "A_ROW" should be "aRow"`
		println(A_ROW, MAX_SIZE, User_Name)
	}

	return LAST_ERROR
}

var each = func(ROW_ID int) { println(ROW_ID) } // want `name "ROW_ID" should be "rowId"`

func one[KEY_TYPE any](X_1 KEY_TYPE) {} // want `name "KEY_TYPE" should be "KeyType"` `name "X_1" should be "X1"`

// A := only declares the names that its block does not have yet.
func reassign(row_id int) { // want `name "row_id" should be "rowId"`
	user_id, first := 1, 2 // want `name "user_id" should be "userId"`
	user_id, second := 3, 4
	row_id, third := 5, 6

	println(row_id, user_id, first, second, third)
}
