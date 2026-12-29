package rules

import (
	"reflect"
	"testing"
)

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
		if got := (RuleSet{"no-unwrapped-errors": &tt.rule}).Fixes(); got != tt.want {
			t.Errorf("%+v: got %d, want %d", tt.rule, got, tt.want)
		}
	}
}

// With knows every setting: what a set has goes on top, and what it leaves out stays.
func TestWithTakesEverySetting(t *testing.T) {
	t.Parallel()

	// value returns one for a field: another one for each n, and an empty list for 0.
	value := func(field reflect.StructField, n int) reflect.Value {
		v := reflect.New(field.Type).Elem()

		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(true)
		case reflect.String:
			v.SetString([]string{"", "a", "b"}[n])
		case reflect.Pointer:
			v.Set(reflect.New(field.Type.Elem()))

			if v.Elem().CanUint() {
				v.Elem().SetUint(uint64(n))
			}
		case reflect.Slice:
			v.Set(reflect.MakeSlice(field.Type, n, n))
		case reflect.Map:
			v.Set(reflect.MakeMap(field.Type))
			for i := range n {
				v.SetMapIndex(reflect.ValueOf(string(rune('a'+i))), reflect.ValueOf(""))
			}
		default:
			t.Fatalf("%s has a type that this test does not know", field.Name)
		}

		return v
	}

	rule := reflect.TypeFor[RuleConfig]()

	for i := range rule.NumField() {
		field := rule.Field(i)

		for _, tt := range []struct{ under, over, want int }{{1, 2, 2}, {1, -1, 1}, {-1, 2, 2}, {1, 0, 0}} {
			if field.Name == "Off" && tt.over < 0 || field.Type.Kind() == reflect.String && tt.over == 0 {
				continue // a rule is on again when a set has it, and an empty text says nothing
			}

			var under, over RuleConfig
			if tt.under >= 0 {
				reflect.ValueOf(&under).Elem().Field(i).Set(value(field, tt.under))
			}

			if tt.over >= 0 {
				reflect.ValueOf(&over).Elem().Field(i).Set(value(field, tt.over))
			}

			before := under
			merged := RuleSet{"use-const": &under}.With(RuleSet{"use-const": &over})

			if got, want := reflect.ValueOf(*merged["use-const"]).Field(i), value(field, tt.want); !reflect.DeepEqual(got.Interface(), want.Interface()) {
				t.Errorf("%s: %v with %v on top is %v", field.Name, tt.under, tt.over, got)
			}

			if !reflect.DeepEqual(under, before) {
				t.Errorf("%s: the set below changed", field.Name)
			}
		}
	}
}

func TestWithSeveralSets(t *testing.T) {
	t.Parallel()

	first := RuleSet{"max-params": {Severity: "error", Max: new(uint16(3))}}
	all := first.With(nil, RuleSet{"max-params": {Max: new(uint16(5))}}, RuleSet{}, RuleSet{"max-params": {Fix: "none"}, "use-const": {}})

	if got := all["max-params"]; got.Severity != "error" || *got.Max != 5 || got.Fix != "none" || all["use-const"].Severity != "warn" {
		t.Errorf("got %+v and %+v", got, all["use-const"])
	}

	if len(first) != 1 || *first["max-params"].Max != 3 {
		t.Error("the first set changed")
	}

	// Nothing on top is nothing to copy.
	if same := first.With(nil, RuleSet{}); reflect.ValueOf(same).Pointer() != reflect.ValueOf(first).Pointer() {
		t.Error("a set without others on top was copied")
	}
}
