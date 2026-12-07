open Lean Elab Command in
#eval show CommandElabM Unit from do
  let n ← liftCoreM <| realizeGlobalConstNoOverload (mkIdent `{{NAME}})
  logInfo m!"{{MARKER}}{(← liftTermElabM (GolemmaBind.signature n)).compress}"
