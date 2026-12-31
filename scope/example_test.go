package scope_test

import (
	"fmt"

	"github.com/qlustra/conduit/scope"
)

func ExampleSelector() {
	sel := scope.Or(
		scope.Has("build").Descendant(scope.Has("log")),
		scope.Has("manifest"),
	)

	buildAncestor, _ := scope.ParseTags("build")
	logNode, _ := scope.ParseTags("log, artifact")
	manifestNode, _ := scope.ParseTags("manifest")

	// Scopes are non-hereditary: a "log" node matches only under a "build" ancestor.
	fmt.Println(sel.Matches([]scope.Tags{buildAncestor}, logNode))
	fmt.Println(sel.Matches(nil, logNode))
	fmt.Println(sel.Matches(nil, manifestNode))
	// Output:
	// true
	// false
	// true
}
