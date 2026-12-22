package carrier_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/layout"
)

type sample struct {
	Name string
}

type sampleCodec struct{}

func (sampleCodec) Marshal(value sample) ([]byte, error)  { return []byte(value.Name), nil }
func (sampleCodec) Unmarshal(data []byte) (sample, error) { return sample{Name: string(data)}, nil }

// userFormat exercises the role inherited by a user-defined wrapper that embeds
// the public generic Format type.
type userFormat struct {
	layout.Format[sample, sampleCodec]
}

// structuralImpostor attempts to mimic a File handler structurally without
// embedding a real Conduit Handler.
type structuralImpostor struct{}

func (structuralImpostor) Path() string                 { return "" }
func (structuralImpostor) Exists() bool                 { return false }
func (*structuralImpostor) ComposePath(string)          {}
func (structuralImpostor) ConduitFile()                 {}
func (structuralImpostor) ConduitBindMetadata(struct{}) {}

func TestBuiltInCarrierRoleGraph(t *testing.T) {
	values := []any{
		layout.Dir{},
		layout.File{},
		layout.Exec{},
		layout.Format[sample, sampleCodec]{},
		layout.TextTemplate[sample]{},
		formats.JSONFile[sample]{},
		formats.YAMLFile[sample]{},
		formats.TOMLFile[sample]{},
		formats.EnvFile{},
		layout.Link{},
		layout.FileLink{},
		layout.DirLink{},
		layout.Slot[string]{},
		layout.FileSlot[string]{},
		layout.LinkSlot[layout.Link]{},
		userFormat{},
	}

	for _, value := range values {
		checkRoleGraph(t, value)
		checkRoleGraph(t, reflect.New(reflect.TypeOf(value)).Interface())
		checkZeroExportedRoleAndBindingSurface(t, reflect.TypeOf(value))
		checkZeroExportedRoleAndBindingSurface(t, reflect.PointerTo(reflect.TypeOf(value)))
	}
}

func TestIsCarrierAndStructuralImpostorRejection(t *testing.T) {
	for _, value := range []any{
		layout.Dir{}, &layout.Dir{},
		layout.File{}, &layout.File{},
		layout.Exec{}, &layout.Exec{},
		formats.JSONFile[sample]{}, &formats.JSONFile[sample]{},
		layout.TextTemplate[sample]{}, &layout.TextTemplate[sample]{},
		layout.Link{}, &layout.Link{},
		layout.FileLink{}, &layout.FileLink{},
		layout.DirLink{}, &layout.DirLink{},
		layout.Slot[string]{}, &layout.Slot[string]{},
		layout.FileSlot[string]{}, &layout.FileSlot[string]{},
		layout.LinkSlot[layout.Link]{}, &layout.LinkSlot[layout.Link]{},
		userFormat{}, &userFormat{},
	} {
		if !carrier.IsCarrier(value) {
			t.Errorf("IsCarrier(%T) = false, want true", value)
		}
		if !carrier.IsCarrierType(reflect.TypeOf(value)) {
			t.Errorf("IsCarrierType(%T) = false, want true", value)
		}
	}

	for _, impostor := range []any{
		nil,
		struct{}{},
		&struct{}{},
		structuralImpostor{},
		&structuralImpostor{},
	} {
		if carrier.IsCarrier(impostor) {
			t.Errorf("IsCarrier(%T) = true, want false", impostor)
		}
	}
	if carrier.IsCarrierType(nil) {
		t.Error("IsCarrierType(nil) = true, want false")
	}
	if carrier.IsCarrierType(reflect.TypeFor[structuralImpostor]()) {
		t.Error("IsCarrierType(structuralImpostor) = true, want false")
	}
}

func checkRoleGraph(t *testing.T, value any) {
	t.Helper()

	switch value.(type) {
	case layout.Dir, *layout.Dir:
		requireRoles(t, value, reflect.TypeFor[carrier.Directory]())
	case layout.File, *layout.File:
		requireRoles(t, value, reflect.TypeFor[carrier.File]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Executable]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Format]())
	case layout.Exec, *layout.Exec:
		requireRoles(t, value, reflect.TypeFor[carrier.File](), reflect.TypeFor[carrier.Executable]())
	case layout.Format[sample, sampleCodec], *layout.Format[sample, sampleCodec],
		formats.JSONFile[sample], *formats.JSONFile[sample],
		formats.YAMLFile[sample], *formats.YAMLFile[sample],
		formats.TOMLFile[sample], *formats.TOMLFile[sample],
		formats.EnvFile, *formats.EnvFile,
		userFormat, *userFormat:
		requireRoles(t, value, reflect.TypeFor[carrier.File](), reflect.TypeFor[carrier.Format]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Template]())
	case layout.TextTemplate[sample], *layout.TextTemplate[sample]:
		requireRoles(t, value, reflect.TypeFor[carrier.File](), reflect.TypeFor[carrier.Format](), reflect.TypeFor[carrier.Template]())
	case layout.Link, *layout.Link:
		requireRoles(t, value, reflect.TypeFor[carrier.AnyLink]())
		rejectRoles(t, value, reflect.TypeFor[carrier.FileLink](), reflect.TypeFor[carrier.DirLink]())
	case layout.FileLink, *layout.FileLink:
		requireRoles(t, value, reflect.TypeFor[carrier.AnyLink](), reflect.TypeFor[carrier.FileLink]())
		rejectRoles(t, value, reflect.TypeFor[carrier.DirLink]())
	case layout.DirLink, *layout.DirLink:
		requireRoles(t, value, reflect.TypeFor[carrier.AnyLink](), reflect.TypeFor[carrier.DirLink]())
		rejectRoles(t, value, reflect.TypeFor[carrier.FileLink]())
	case layout.Slot[string], *layout.Slot[string]:
		requireRoles(t, value, reflect.TypeFor[carrier.DirSlot]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Directory](), reflect.TypeFor[carrier.File]())
	case layout.FileSlot[string], *layout.FileSlot[string]:
		requireRoles(t, value, reflect.TypeFor[carrier.FileSlot]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Directory](), reflect.TypeFor[carrier.File]())
	case layout.LinkSlot[layout.Link], *layout.LinkSlot[layout.Link]:
		requireRoles(t, value, reflect.TypeFor[carrier.LinkSlot]())
		rejectRoles(t, value, reflect.TypeFor[carrier.Directory](), reflect.TypeFor[carrier.File]())
	default:
		t.Fatalf("unexpected test value %T", value)
	}
}

func checkZeroExportedRoleAndBindingSurface(t *testing.T, typ reflect.Type) {
	t.Helper()
	if typ.Kind() == reflect.Struct {
		for i := range typ.NumField() {
			field := typ.Field(i)
			if field.IsExported() && (strings.HasSuffix(field.Name, "Role") || field.Name == "Anchor") {
				t.Errorf("%v exposes internal embedded field %s", typ, field.Name)
			}
		}
	}
	forbidden := map[string]bool{
		"ConduitDirectory":    true,
		"ConduitFile":         true,
		"ConduitExecutable":   true,
		"ConduitFormat":       true,
		"ConduitTemplate":     true,
		"ConduitAnyLink":      true,
		"ConduitFileLink":     true,
		"ConduitDirLink":      true,
		"ConduitDirSlot":      true,
		"ConduitFileSlot":     true,
		"ConduitLinkSlot":     true,
		"ConduitBindMetadata": true,
	}
	for i := range typ.NumMethod() {
		name := typ.Method(i).Name
		if forbidden[name] {
			t.Errorf("%v unexpectedly exports internal method %s", typ, name)
		}
	}
}

func requireRoles(t *testing.T, value any, roles ...reflect.Type) {
	t.Helper()
	valueType := reflect.TypeOf(value)
	for _, role := range roles {
		if !valueType.Implements(role) {
			t.Errorf("%T does not implement role %v", value, role)
		}
	}
}

func rejectRoles(t *testing.T, value any, roles ...reflect.Type) {
	t.Helper()
	valueType := reflect.TypeOf(value)
	for _, role := range roles {
		if valueType.Implements(role) {
			t.Errorf("%T unexpectedly implements role %v", value, role)
		}
	}
}
