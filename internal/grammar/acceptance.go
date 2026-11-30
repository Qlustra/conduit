package grammar

import (
	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/intel/rules/typerule"
)

func (Directory) Accept() typerule.RuleAPI { return typerule.Type().Satisfies[carrier.Directory]() }
func (File) Accept() typerule.RuleAPI      { return typerule.Type().Satisfies[carrier.File]() }
func (Exec) Accept() typerule.RuleAPI      { return typerule.Type().Satisfies[carrier.Executable]() }
func (Format) Accept() typerule.RuleAPI    { return typerule.Type().Satisfies[carrier.Format]() }
func (Template) Accept() typerule.RuleAPI  { return typerule.Type().Satisfies[carrier.Template]() }
func (Link) Accept() typerule.RuleAPI      { return typerule.Type().Satisfies[carrier.AnyLink]() }
func (FileLink) Accept() typerule.RuleAPI  { return typerule.Type().Satisfies[carrier.FileLink]() }
func (DirLink) Accept() typerule.RuleAPI   { return typerule.Type().Satisfies[carrier.DirLink]() }
func (Slot) Accept() typerule.RuleAPI      { return typerule.Type().Satisfies[carrier.DirSlot]() }
func (FileSlot) Accept() typerule.RuleAPI  { return typerule.Type().Satisfies[carrier.FileSlot]() }
func (LinkSlot) Accept() typerule.RuleAPI  { return typerule.Type().Satisfies[carrier.LinkSlot]() }
