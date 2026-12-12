-- Not `open Lean ... in`: see GolemmaBind.resolve.
#eval show Lean.Elab.Command.CommandElabM Unit from do
  Lean.logInfo m!"{{MARKER}}{(← GolemmaDescribe.gen #[{{NAMES}}] #[{{FUNCS}}]).compress}"
