package rules

import "testing"

// A rule that is off can be on in an override, which keeps what the config says of its fixes.
func TestFixesOfARuleThatIsOff(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		rule RuleConfig
		want uint8
	}{
		{RuleConfig{}, IssueUnsafeFixableFlag},
		{RuleConfig{Off: true}, 0},
		{RuleConfig{Fix: "safe"}, IssueFixableFlag},
		{RuleConfig{Off: true, Fix: "safe"}, IssueFixableFlag},
		{RuleConfig{Fix: "none"}, 0},
	} {
		if got := (RuleSet{"no-unwrapped-errors": tt.rule}).Fixes(); got != tt.want {
			t.Errorf("%+v: got %d, want %d", tt.rule, got, tt.want)
		}
	}
}
