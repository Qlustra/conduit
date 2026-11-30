package carrier_test

import (
	"reflect"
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

	callWitnesses(t, value)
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

func callWitnesses(t *testing.T, value any) {
	t.Helper()
	typeOfValue := reflect.TypeOf(value)
	var zero any
	if typeOfValue.Kind() == reflect.Pointer {
		zero = reflect.New(typeOfValue.Elem()).Interface()
	} else {
		zero = reflect.New(typeOfValue).Elem().Interface()
	}
	if role, ok := value.(carrier.Directory); ok {
		if got := role.ConduitDirectory(); got != (carrier.DirectoryRole{}) {
			t.Errorf("%T ConduitDirectory() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.File); ok {
		if got := role.ConduitFile(); got != (carrier.FileRole{}) {
			t.Errorf("%T ConduitFile() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.Executable); ok {
		if got := role.ConduitExecutable(); got != (carrier.ExecutableRole{}) {
			t.Errorf("%T ConduitExecutable() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.Format); ok {
		if got := role.ConduitFormat(); got != (carrier.FormatRole{}) {
			t.Errorf("%T ConduitFormat() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.Template); ok {
		if got := role.ConduitTemplate(); got != (carrier.TemplateRole{}) {
			t.Errorf("%T ConduitTemplate() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.AnyLink); ok {
		if got := role.ConduitAnyLink(); got != (carrier.AnyLinkRole{}) {
			t.Errorf("%T ConduitAnyLink() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.FileLink); ok {
		if got := role.ConduitFileLink(); got != (carrier.FileLinkRole{}) {
			t.Errorf("%T ConduitFileLink() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.DirLink); ok {
		if got := role.ConduitDirLink(); got != (carrier.DirLinkRole{}) {
			t.Errorf("%T ConduitDirLink() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.DirSlot); ok {
		if got := role.ConduitDirSlot(); got != (carrier.DirSlotRole{}) {
			t.Errorf("%T ConduitDirSlot() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.FileSlot); ok {
		if got := role.ConduitFileSlot(); got != (carrier.FileSlotRole{}) {
			t.Errorf("%T ConduitFileSlot() = %#v, want zero witness", value, got)
		}
	}
	if role, ok := value.(carrier.LinkSlot); ok {
		if got := role.ConduitLinkSlot(); got != (carrier.LinkSlotRole{}) {
			t.Errorf("%T ConduitLinkSlot() = %#v, want zero witness", value, got)
		}
	}

	// Compare against a separately constructed zero of the same type. DeepEqual
	// walks both values in place; it does not copy slot mutexes into snapshots.
	if !reflect.DeepEqual(value, zero) {
		t.Errorf("%T witness calls mutated the zero-value carrier", value)
	}
}
