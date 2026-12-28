package rules

var namingRules = []RuleMetadata{
	{
		ID:       MaxReceiverNameLengthID,
		Name:     "max-receiver-name-length",
		Summary:  "Use short receiver names, as is usual in Go.",
		Message:  "receiver name %1 in method %2 exceeds the configured limit of %n characters",
		Preset:   Strict,
		Defaults: RuleConfig{Max: new(uint16(1))},
		Settings: []Setting{{Key: "max", Summary: "The most characters that a receiver name can have."}},
		Wrong: `
func (client *Client) Close() error`,
		Right: `
func (c *Client) Close() error`,
		Same: []string{"revive receiver-naming"},
	},
	{
		ID:       UseExportedNamePatternID,
		Name:     "use-exported-name-pattern",
		Summary:  "Use exported names that match a pattern.",
		Message:  "exported %a %2 does not match the configured naming pattern",
		Preset:   All,
		Defaults: RuleConfig{Pattern: "^[A-Z][A-Za-z0-9]*$"},
		Settings: []Setting{{Key: "pattern", Summary: "The regular expression that each name must match."}},
		Wrong: `
type User_ID int`,
		Right: `
type UserID int`,
	},
	{
		ID:       UseImportAliasPatternID,
		Name:     "use-import-alias-pattern",
		Summary:  "Use import aliases that match a pattern.",
		Message:  "import alias %1[ for package %2] {does not match|is denied by} the configured naming rule",
		Preset:   Strict,
		Defaults: RuleConfig{Pattern: "^[a-z][a-z0-9]*$"},
		Settings: []Setting{
			{Key: "pattern", Summary: "The regular expression that each alias must match."},
			{Key: "deny", Example: `["^v[0-9]+$"]`, Summary: "Regular expressions that no alias can match."},
		},
		Wrong: `
import apiClient "example.com/api/client"`,
		Right: `
import apiclient "example.com/api/client"`,
		Same: []string{"revive import-alias-naming"},
	},
	{
		ID:      NoBuiltinShadowingID,
		Name:    "no-builtin-shadowing",
		Summary: "Keep the names of the language, such as len and error, for what they are.",
		Message: "%1 hides the predeclared {function|type|constant} of the same name",
		Preset:  Strict,
		Settings: []Setting{
			{Key: "allow", Example: `["max", "min"]`, Summary: "Names that other things can have."},
		},
		Wrong: `
func cut(text string, len int) string {
	return text[:len]
}`,
		Right: `
func cut(text string, length int) string {
	return text[:length]
}`,
		Same: []string{
			"revive redefines-builtin-id", "predeclared", "gocritic builtinShadow", "gocritic builtinShadowDecl",
		},
	},
	{
		ID:      NoDurationUnitSuffixID,
		Name:    "no-duration-unit-suffix",
		Summary: "Leave units of time out of the name of a time.Duration, which is the same in all of them.",
		Message: "%1 is a time.Duration, which has no unit; drop %2 from its name",
		Preset:  Strict,
		Wrong: `
const timeoutSecs = 5 * time.Second`,
		Right: `
const timeout = 5 * time.Second`,
		Same: []string{"revive time-naming", "staticcheck ST1011"},
	},
	{
		ID:      NoGenericReceiverNamesID,
		Name:    "no-generic-receiver-names",
		Summary: "Name a receiver after its type, not this or self, and leave it out when the method does not use it.",
		Message: "receiver name %1 {says nothing of its type; use a letter or two of %2|is not needed; leave it out}",
		Preset:  Strict,
		Fixes:   IssueFixableFlag,
		Wrong: `
func (this *Client) Close() error`,
		Right: `
func (c *Client) Close() error`,
		Same: []string{"revive receiver-naming", "staticcheck ST1006"},
	},
	{
		ID:      NoRepeatedPackageNameID,
		Name:    "no-repeated-package-name",
		Summary: "Leave the name of the package out of what it exports, since callers write it anyway.",
		Message: "other packages will write %a, which repeats itself; call it %2",
		Preset:  Strict,
		Wrong: `
package user

type UserStore struct{ path string }`,
		Right: `
package user

type Store struct{ path string }`,
		Same: []string{"revive exported"},
	},
	{
		ID:      UseConsistentReceiverNamesID,
		Name:    "use-consistent-receiver-names",
		Summary: "Give the receiver the same name in all the methods of a type.",
		Message: "receiver name %1 should be %2, as in the other methods of its type",
		Preset:  Strict,
		Wrong: `
func (c *Client) Open() error

func (cl *Client) Close() error`,
		Right: `
func (c *Client) Open() error

func (c *Client) Close() error`,
		Same: []string{"revive receiver-naming", "staticcheck ST1016"},
	},
	{
		ID:      UseErrorNamingID,
		Name:    "use-error-naming",
		Summary: "Start the names of error variables with Err, or with err when only the package uses them.",
		Message: "error %1 should have a name such as %2",
		Preset:  Strict,
		Wrong: `
var NotFound = errors.New("not found")`,
		Right: `
var ErrNotFound = errors.New("not found")`,
		Same: []string{"revive error-naming", "staticcheck ST1012", "errname"},
	},
	{
		ID:      UseGoNamingID,
		Name:    "use-go-naming",
		Summary: "Write names in camel case, as Go does, and not with underscores.",
		Message: "name %1 should be %2",
		Preset:  Strict,
		Settings: []Setting{{
			Key: "allow", Values: `check:"regexp"`, Example: `["^[A-Z][A-Z0-9_]*$"]`,
			Summary: "Regular expressions for the names that can stay as they are.",
		}},
		Wrong: `
const MAX_RETRIES = 3`,
		Right: `
const MaxRetries = 3`,
		Same: []string{"revive var-naming", "staticcheck ST1003"},
	},
	{
		ID:      UseInitialismsID,
		Name:    "use-initialisms",
		Summary: "Write initialisms such as ID and URL in one case, as the standard library does.",
		Message: "name %1 should be %2",
		Preset:  Strict,
		Settings: []Setting{
			{Key: "allow", Example: `["ID"]`, Summary: "The usual initialisms that can be in any case."},
			{Key: "words", Example: `["GRPC"]`, Summary: "More initialisms, besides the usual ones."},
		},
		Wrong: `
func userUrl(userId int) string`,
		Right: `
func userURL(userID int) string`,
		Same: []string{"revive var-naming", "staticcheck ST1003"},
	},
	{
		ID:      NoConfusingNamesID,
		Name:    "no-confusing-names",
		Summary: "Give functions, methods and fields names that differ in more than capital letters.",
		Message: "%1 and %2 differ only in capital letters; give one of them another name",
		Preset:  Strict,
		Wrong: `
func readURL(path string) error

func readUrl(path string) error`,
		Right: `
func readURL(path string) error

func readLocalURL(path string) error`,
		Same: []string{"revive confusing-naming"},
	},
	{
		ID:      NoImportShadowingID,
		Name:    "no-import-shadowing",
		Summary: "Give a variable another name than a package that the file imports, which it would hide.",
		Message: "%1 hides the import of %2; use another name",
		Preset:  Strict,
		Wrong: `
import "net/url"

func host(url *url.URL) string { return url.Host }`,
		Right: `
import "net/url"

func host(u *url.URL) string { return u.Host }`,
		Same: []string{"revive import-shadowing", "gocritic importShadow"},
	},
	{
		ID:       NoStdPackageNamesID,
		Name:     "no-std-package-names",
		Summary:  "Give a package another name than those of the standard library, so that a file can use both.",
		Message:  "package name %1 is that of %2 in the standard library; use another one",
		Preset:   Strict,
		Defaults: RuleConfig{Kinds: []string{"common"}},
		Settings: []Setting{
			{Key: "allow", Example: `["errors"]`, Summary: "Names of the standard library that a package can have."},
			{
				Key: "kinds", Values: `enum:"common,other"`,
				Summary: "The packages that count: those that most programs use, and the other ones.",
			},
		},
		Wrong: `
package http

type Client struct{ retries int }`,
		Right: `
package httpclient

type Client struct{ retries int }`,
		Same: []string{"revive package-naming"},
	},
	{
		ID:      NoVaguePackageNamesID,
		Name:    "no-vague-package-names",
		Summary: "Name a package after what it is for, and not util or common.",
		Message: "package name %1 says nothing of what the package is for; name it after that",
		Preset:  Strict,
		Settings: []Setting{
			{Key: "allow", Example: `["api", "types"]`, Summary: "Names that a package can have."},
			{Key: "words", Example: `["lib"]`, Summary: "More names that say nothing, besides the usual ones."},
		},
		Wrong: `
package utils

func ParseSize(text string) (bytes int64, err error)`,
		Right: `
package filesize

func Parse(text string) (bytes int64, err error)`,
		Same: []string{"revive package-naming"},
	},
	{
		ID:      UseEpochUnitSuffixID,
		Name:    "use-epoch-unit-suffix",
		Summary: "End the name of a Unix time with its unit, since the number does not say which one it is in.",
		Message: "%1 is in {seconds|milliseconds|microseconds|nanoseconds}; say so in its name, such as %2",
		Preset:  Strict,
		Wrong: `
var started = time.Now().UnixMilli()`,
		Right: `
var startedMs = time.Now().UnixMilli()`,
		Same: []string{"revive epoch-naming"},
	},
	{
		ID:       UseFileNamePatternID,
		Name:     "use-file-name-pattern",
		Summary:  "Use file names that match a pattern.",
		Message:  "file name %1 does not match the configured naming pattern",
		Preset:   Strict,
		Defaults: RuleConfig{Pattern: `^[A-Za-z0-9_][A-Za-z0-9_.-]*\.go$`},
		Settings: []Setting{{Key: "pattern", Summary: "The regular expression that the name of each file must match."}},
		Wrong: `
// user store.go
package store`,
		Right: `
// user_store.go
package store`,
		Same: []string{"revive filename-format"},
	},
	{
		ID:      UseLowercaseLocalsID,
		Name:    "use-lowercase-locals",
		Summary: "Start the names of parameters, results and local variables with a lower-case letter.",
		Message: "%1 is only known in its function; start its name in lower case[, as %2]",
		Preset:  Strict,
		Wrong: `
func greet(Name string) string { return "Hello, " + Name }`,
		Right: `
func greet(name string) string { return "Hello, " + name }`,
		Same: []string{"revive unexported-naming", "gocritic captLocal"},
	},
	{
		ID:      UseMatchingPackageNameID,
		Name:    "use-matching-package-name",
		Summary: "Give a package the name of its folder, which is what people see when they import it.",
		Message: "package %1 is in the folder %2; give both the same name",
		Preset:  Strict,
		Settings: []Setting{
			{Key: "allow", Example: `["gen"]`, Summary: "Folders whose packages can have any name."},
		},
		Wrong: `
// storage/store.go
package store`,
		Right: `
// storage/store.go
package storage`,
		Same: []string{"revive package-directory-mismatch"},
	},
	{
		ID:      UsePackageNameFormatID,
		Name:    "use-package-name-format",
		Summary: "Write the name of a package in lower case and without underscores.",
		Message: "package name %1 {should have no capital letters or underscores|" +
			"does not match the configured pattern}[; use %2]",
		Preset:   Strict,
		Defaults: RuleConfig{Pattern: "^[^A-Z_]+$"},
		Settings: []Setting{{Key: "pattern", Summary: "The regular expression that the name of each package must match."}},
		Wrong: `
package user_store`,
		Right: `
package userstore`,
		Same: []string{"revive package-naming", "staticcheck ST1003"},
	},
	{
		ID:      NoRestrictedCharactersID,
		Name:    "no-restricted-characters",
		Summary: "Write names without the characters that your team agreed to avoid.",
		Message: "name %1 has %2, which is not allowed; use another name",
		Settings: []Setting{{
			Key: "characters", Example: `["ß", "é"]`,
			Summary: "The characters that no name can have. A text of several is for names with all of them in a row.",
		}},
		With: `{ "characters": ["ß"] }`,
		Wrong: `
const straße = "Main Street"`,
		Right: `
const street = "Main Street"`,
		Same: []string{"revive banned-characters"},
	},
}
