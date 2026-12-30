package naming

import (
	"slices"
	"strings"
	"testing"
)

func TestUnexported(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"Name": "name", "UserName": "userName", "UserId": "userID", "HTTPServer": "httpServer", "ID": "id", "IDs": "ids",
		"IDsByName": "idsByName", "URLs": "urls", "PCRs": "pcrs", "APIURL": "apiurl", "ETag": "eTag", "CAFiles": "caFiles",
		"HTTPs": "https", "HTTP2Server": "http2Server", "MD5": "md5", "SHA256Sum": "sha256Sum", "PI4A": "pi4a", "P1div2": "p1div2",
		"G1IntM1": "g1IntM1", "ECMODE31BIT": "ecmode31bit", "ÀÉtat": "àÉtat", "État": "état", "ÉTÉ": "été",
		"HttpUrl": "httpURL", "HTTPUrl": "httpURL", "HttpServerUrl": "httpServerURL", "UrlId": "urlID", "IdUrl": "idURL",
		"Utf8Name": "utf8Name", "UTF8Name": "utf8Name", "MAX_RETRIES": "maxRetries", "USER_ID": "userID", "HTTP_URL": "httpURL",
		"URL_PATH": "urlPath", "Get_Url": "getURL", "A_ROW": "aRow", "T_A": "tA", "ÉTÉ_ÀB": "étéÀb", "TLS_1_3": "tls1_3",
		"Version_1_2": "version1_2", "UTF8_NAME": "utf8Name", "Name_": "name", "MAX__SIZE": "maxSize",
		"Type": "", "Len": "", "Func": "", "String": "", "Error": "", "Nil": "", "TYPE_": "", "Len_": "",
	} {
		names := &Initialisms{}

		got := names.unexported(name)
		if got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}

		if again := names.goName(got); got != "" && again != got {
			t.Errorf("%s: got %q, which should be %q", name, got, again)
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
		"deprecated":      {[]string{"\n// Deprecated: use aB.\nfunc ab() {}\nfunc aB() {}\n"}, nil},
		"the second one":  {[]string{"\nfunc ab() {}\n\n// aB is deprecated.\n// It still works.\nfunc aB() {}\n"}, nil},
		"in capitals":     {[]string{"\n// DEPRECATED: use aB.\nfunc ab() {}\nfunc aB() {}\n"}, nil},
		"with CRLF":       {[]string{"\r\n// Deprecated: use aB.\r\n//\r\n// Or c.\r\nfunc ab() {}\r\nfunc aB() {}\r\n"}, nil},
		"another comment": {[]string{"\n// Deprecated: gone.\n\nfunc ab() {}\nvar deprecated = 1\nfunc aB() {}\n"}, []string{"aB", "ab"}},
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

		if got := Twins(srcs, srcs); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// Units of epochUnits.
const (
	seconds = iota
	millis
	micros
	nanos
)

func TestSaysUnit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string][]int{
		"now": nil, "createdAt": nil, "status": {micros}, "items": {millis}, "columns": {nanos}, "IDs": nil, "µ": nil,
		"nowS": {seconds}, "nowSec": {seconds}, "nowSecs": {seconds}, "now_seconds": {seconds}, "unixtime": {seconds},
		"Epoch": {seconds}, "UNIX_TIME": {seconds}, "secondTry": {seconds}, "secret": {seconds},
		"nowMs": {millis}, "nowMS": {millis}, "nowms": {millis}, "MS": {millis}, "msSinceStart": {millis},
		"nowMilli": {millis}, "nowMillis": {millis}, "nowmillis": {millis}, "NOW_MSEC": {millis}, "millisec": {millis},
		"nowUs": {micros}, "nowus": {micros}, "nowµs": {micros}, "µs": {micros}, "now_micro": {micros}, "nowUsec": {micros},
		"nowNs": {nanos}, "nowNANO": {nanos}, "nowNanos": {nanos}, "nsNow": {nanos}, "NanosecondsNow": {nanos},
		"unixMs": {millis}, "epochNano": {nanos}, "createdMsec": {millis}, "unix_us": {micros}, "millisSinceEpoch": {millis},
		"microBatchEpoch": {seconds, micros}, "nanoTime": {nanos}, "nsUpdatedUnix": {seconds, nanos},
		"usEastEpoch": {seconds, micros}, "msToNs": {millis, nanos}, "secondsToMs": {seconds, millis},
	} {
		for unit := range epochUnits {
			if got := saysUnit(name, unit); got != slices.Contains(want, unit) {
				t.Errorf("%s says %s: got %v", name, epochUnits[unit].suffix, got)
			}
		}
	}
}

func TestWithUnit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"now": "nowMs", "now2": "now2Ms", "Now": "NowMs", "createdSec": "createdMs", "createdSeconds": "createdMs",
		"unixNano": "unixMs", "nanosSinceStart": "msSinceStart", "NanosSinceStart": "MsSinceStart", "ns": "ms", "NS": "Ms",
		"seconds": "ms", "startS": "startMs", "secondTry": "secondTryMs", "microBatch": "microBatchMs", "nsUpdated": "nsUpdatedMs",
		"created_at": "created_at_ms", "created_sec": "created_ms", "CREATED_AT": "CREATED_AT_MS", "CREATED_SEC": "CREATED_MS",
		"_created": "_createdMs", "STARTED": "STARTEDMs", "größe": "größeMs",
	} {
		if got := withUnit(name, millis); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

// The name that the message suggests is one that the rule takes.
func TestWithUnit_IsSaid(t *testing.T) {
	t.Parallel()

	words := []string{"now", "at", "unix", "epoch", "url", "2", "s", "second", "micro", "ns", "started", "ID", "É"}
	for _, unit := range epochUnits {
		words = append(words, slices.Concat(unit.words, unit.ends, unit.parts)...)
	}

	styles := map[string]func(a, b, c string) string{
		"camel":  func(a, b, c string) string { return a + title(b) + title(c) },
		"pascal": func(a, b, c string) string { return title(a) + title(b) + title(c) },
		"snake":  func(a, b, c string) string { return a + "_" + b + "_" + c },
		"shout":  func(a, b, c string) string { return strings.ToUpper(a + "_" + b + "_" + c) },
		"lower":  func(a, b, c string) string { return a + b + c },
		"short":  func(a, b, _ string) string { return a + title(b) },
		"one":    func(a, _, _ string) string { return a },
	}

	for style, name := range styles {
		for _, a := range words {
			for _, b := range words {
				for _, c := range []string{"now", "sec", "ms", "nanos"} {
					name := name(a, b, c)
					for unit := range epochUnits {
						if better := withUnit(name, unit); !saysUnit(better, unit) {
							t.Fatalf("%s: %q is in %s, but the rule does not take %q", style, name, epochUnits[unit].suffix, better)
						}
					}
				}
			}
		}
	}
}

// The unit is what the letters from the last capital on say, whatever the capitals of other languages.
func TestUnitOf(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"timeoutSecs": "Secs", "timeoutMS": "MS", "timeoutMs": "Ms", "delayMins": "Mins", "waitHour": "Hour",
		"delayMin": "", "secs": "", "Secs": "", "MS": "", "timeout": "", "": "", "x": "", "timeoutSecsÉ": "", "éSec": "Sec",
		"timeoutSecÉté": "", "ÉSecs": "Secs", "timeoutS": "", "itemS": "", "HMS": "MS",
	} {
		if got := unitOf(name); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

// No name in lower case is wrong, so nothing looks for the initialisms in one.
func TestWrongIn_LowerCase(t *testing.T) {
	t.Parallel()

	names := &Initialisms{Words: []string{"PCR", "Kit"}}

	for _, word := range []string{"id", "ids", "url", "api", "https", "pcr", "kit", "name", "x"} {
		if fixed := names.inCase(word, true); fixed != word || names.wrongIn(word) {
			t.Errorf("%s: got %q", word, fixed)
		}

		if !names.wrongIn("a"+strings.ToUpper(word[:1])+word[1:]) && names.has(word) && word != "x" {
			t.Errorf("%s is fine after another word", word)
		}
	}
}
