package linter

import (
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/bestpractices"
	"github.com/serenitysz/serenity/internal/rules/complexity"
	"github.com/serenitysz/serenity/internal/rules/correctness"
	"github.com/serenitysz/serenity/internal/rules/errs"
	"github.com/serenitysz/serenity/internal/rules/imports"
	"github.com/serenitysz/serenity/internal/rules/naming"
	"github.com/serenitysz/serenity/internal/rules/style"
)

// newActiveRules returns the rules that are on in set, for a config with that many overrides.
func newActiveRules(set rules.RuleSet, overrides int) *ActiveRules {
	a := &ActiveRules{fixFlags: map[uint16]uint8{}, set: set, next: make([]atomic.Pointer[ActiveRules], overrides)}

	for id := range uint16(rules.RuleIDLimit()) {
		name := rules.GetRuleName(id)
		if !set.On(name) {
			continue
		}

		rule, limit := set[name], 0
		if rule.Max != nil {
			limit = int(*rule.Max)
		}

		if rule.Fix != "" {
			a.fixFlags[id] = rules.FixFlag(rule.Fix)
		}

		a.add(id, rule, limit)
	}

	return a
}

// add adds a rule to the lists of the nodes that it looks at. limit is its max, or 0.
func (a *ActiveRules) add(id uint16, set rules.RuleConfig, limit int) {
	severity := rules.ParseSeverity(set.Severity)

	switch id {
	case rules.UseErrorStringFormatID:
		a.ReturnStmt = append(a.ReturnStmt, &errs.UseErrorStringFormatRule{Severity: severity})
	case rules.NoUnwrappedErrorsID:
		a.ReturnStmt = append(a.ReturnStmt, &errs.NoUnwrappedErrorsRule{Severity: severity})
	case rules.NoDotImportsID:
		a.ImportSpec = append(a.ImportSpec, &imports.NoDotImportsRule{Severity: severity})
	case rules.NoRestrictedImportsID:
		a.ImportSpec = append(a.ImportSpec, imports.NewNoRestrictedImportsRule(severity, set.Packages))
	case rules.NoRedundantImportAliasID:
		a.ImportSpec = append(a.ImportSpec, &imports.NoRedundantImportAliasRule{Severity: severity})
	case rules.NoDeferInLoopID:
		a.DeferStmt = append(a.DeferStmt, &bestpractices.NoDeferInLoopRule{Severity: severity})
	case rules.UseContextFirstID:
		a.FuncDecl = append(a.FuncDecl, &bestpractices.UseContextFirstRule{Severity: severity})
	case rules.NoBareReturnsID:
		a.ReturnStmt = append(a.ReturnStmt, &bestpractices.NoBareReturnsRule{Severity: severity, Limit: limit})
	case rules.NoMagicNumbersID:
		a.BasicLit = append(a.BasicLit, &bestpractices.NoMagicNumbersRule{Severity: severity, Allow: set.Allow})
	case rules.UseSliceCapacityID:
		a.BlockStmt = append(a.BlockStmt, &bestpractices.UseSliceCapacityRule{Severity: severity})
	case rules.MaxParamsID:
		a.FuncDecl = append(a.FuncDecl, &bestpractices.MaxParamsRule{Severity: severity, Limit: limit})
	case rules.NoEmptyStructsID:
		a.TypeSpec = append(a.TypeSpec, &bestpractices.NoEmptyStructsRule{Severity: severity})
	case rules.UseConstID:
		a.ValueSpec = append(a.ValueSpec, &bestpractices.UseConstRule{Severity: severity})
	case rules.UseGetterReturnID:
		a.FuncDecl = append(a.FuncDecl, &bestpractices.UseGetterReturnRule{Severity: severity})
	case rules.NoEmptyBlocksID:
		a.BlockStmt = append(a.BlockStmt, &correctness.NoEmptyBlocksRule{Severity: severity})
	case rules.NoAmbiguousReturnsID:
		a.FuncDecl = append(a.FuncDecl, &correctness.NoAmbiguousReturnsRule{Severity: severity, Limit: limit})
	case rules.NoBoolLiteralCompareID:
		a.BinaryExpr = append(a.BinaryExpr, &correctness.NoBoolLiteralCompareRule{Severity: severity})
	case rules.MaxFuncLinesID:
		a.FuncDecl = append(a.FuncDecl, &complexity.MaxFuncLinesRule{Severity: severity, Limit: limit})
	case rules.MaxLineLengthID:
		a.File = append(a.File, &complexity.MaxLineLengthRule{Severity: severity, Limit: limit})
	case rules.MaxReceiverNameLengthID:
		a.FuncDecl = append(a.FuncDecl, &naming.MaxReceiverNameLengthRule{Severity: severity, Limit: limit})
	case rules.UseExportedNamePatternID:
		rule := naming.NewUseExportedNamePatternRule(severity, set.Pattern)
		a.FuncDecl = append(a.FuncDecl, rule)
		a.TypeSpec = append(a.TypeSpec, rule)
		a.ValueSpec = append(a.ValueSpec, rule)
		a.Field = append(a.Field, rule)
	case rules.UseImportAliasPatternID:
		a.ImportSpec = append(a.ImportSpec, naming.NewUseImportAliasPatternRule(severity, set.Pattern))
	case rules.UseIncDecID:
		a.AssignStmt = append(a.AssignStmt, &style.UseIncDecRule{Severity: severity})
	}
}
