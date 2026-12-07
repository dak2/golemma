package lean

// Value is a Go type that stands for a Lean type, such as a structure or an
// inductive type. Bind checks the name against the bound function's
// signature.
type Value interface {
	// LeanType returns the Lean type's full name, such as "Spec.Session".
	LeanType() string
}
