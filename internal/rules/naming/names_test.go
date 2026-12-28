package naming

import (
	"slices"
	"testing"
)

func TestUnexported(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Name": "name", "UserName": "userName", "UserId": "userID", "HTTPServer": "httpServer", "ID": "id", "IDs": "ids",
		"IDsByName": "idsByName", "URLs": "urls", "PCRs": "pcrs", "APIURL": "apiurl", "ETag": "eTag", "CAFiles": "caFiles",
		"HTTPs": "https", "HTTP2Server": "http2Server", "MD5": "md5", "SHA256Sum": "sha256Sum", "PI4A": "pi4a", "P1div2": "p1div2",
		"G1IntM1": "g1IntM1", "ECMODE31BIT": "ecmode31bit", "ÀÉtat": "àÉtat", "État": "état", "ÉTÉ": "été",
		"Type": "", "Len": "", "Func": "", "String": "", "Error": "", "Nil": "",
	} {
		if got := (&Initialisms{}).unexported(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestIsNotation(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]bool{
		"X": true, "X1": true, "Rn": true, "KB": true, "KiB": true, "MiB": true, "P256": true, "Δt": true, "R12Z": true,
		"DB": true, "ID": false, "IP": false, "Max": false, "XYZ": false, "Name": false, "ABiB": true, "ABCiB": false,
	} {
		if got := isNotation(name); got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

func TestTwins(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		files, want []string
	}{
		"nothing":         {nil, nil},
		"other names":     {[]string{"\nfunc a() {}\nfunc ab() {}\n"}, nil},
		"in a file":       {[]string{"\nfunc readURL() {}\nfunc readUrl() {}\n"}, []string{"readURL", "readUrl"}},
		"in two files":    {[]string{"\nfunc readURL() {}\n", "\nfunc readUrl() {}\n"}, []string{"readURL", "readUrl"}},
		"three of them":   {[]string{"\nfunc aBC() {}\nfunc aBc() {}\nfunc abc() {}\n"}, []string{"aBC", "aBc", "abc"}},
		"methods":         {[]string{"\nfunc (t T) GetId() {}\nfunc (u *U[K]) GetID() {}\n"}, []string{"GetID", "GetId"}},
		"generic":         {[]string{"\nfunc MapOf[K any]() {}\nfunc Mapof() {}\n"}, []string{"MapOf", "Mapof"}},
		"the same name":   {[]string{"\nfunc init() {}\nfunc init() {}\nfunc (t T) init() {}\n"}, nil},
		"exported or not": {[]string{"\nfunc Close() {}\nfunc close() {}\n"}, nil},
		"a file twice":    {[]string{"\nfunc (f F) Readdir() {}\nfunc (f F) ReadDir() {}\n"}, nil},
		"not ASCII":       {[]string{"\nfunc größe() {}\nfunc grÖSSE() {}\nfunc größE() {}\n"}, []string{"größE", "größe"}},
		"not a function":  {[]string{"\n// func readURL()\nvar readURL = 1\n\tfunc readUrl() {}\n"}, nil},
		"cut":             {[]string{"\nfunc ", "\nfunc (", "\nfunc (t T) ", "\nfunc a", "\nfunc ()", "\nfunc (a("}, nil},
	} {
		srcs := func(yield func([]byte) bool) {
			for _, src := range tt.files {
				if !yield([]byte(src)) {
					return
				}
			}
		}

		if got := Twins(srcs); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}
