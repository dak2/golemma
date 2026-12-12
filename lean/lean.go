package lean

// Value is a Go type that stands for a Lean type, such as a structure or an
// inductive type. Bind checks the name against the bound function's
// signature.
type Value interface {
	// LeanType returns the Lean type's full name, such as "Spec.Session".
	LeanType() string
}

// Shaped is a Value from golemma gen. Bind checks LeanShape against the
// Lean definition, so a type not regenerated after a Lean change fails at
// bind time instead of at decode time.
type Shaped interface {
	Value
	// LeanShape returns a fingerprint of the Lean definition of the type and
	// of every type it reaches. It also depends on how golemma describes
	// types, so a golemma upgrade may require regenerating.
	LeanShape() string
}
