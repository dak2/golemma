open Lean Elab Command in
#eval show CommandElabM Unit from do
  let n ← liftCoreM <| realizeGlobalConstNoOverload (mkIdent (String.toName {{NAME}}))
  let axs ← collectAxioms n
  logInfo m!"{{MARKER}}{(toJson (axs.map (·.toString))).compress}"
