-- Not `open Lean ... in`: see GolemmaBind.resolve.
#eval show Lean.Elab.Command.CommandElabM Unit from do
  Lean.logInfo m!"{{MARKER}}{(← GolemmaDescribe.signature `{{NAME}} #[{{SHAPES}}]).compress}"
