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
		Message:  "import alias %1[ for package %2] does not match the configured naming rule",
		Preset:   Strict,
		Defaults: RuleConfig{Pattern: "^[a-z][a-z0-9]*$"},
		Settings: []Setting{{Key: "pattern", Summary: "The regular expression that each alias must match."}},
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
}
