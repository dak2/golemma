-- Not `open Lean ... in`: the user's names would resolve against Lean's,
-- such as State against Lean.Elab.Command.State.
#eval show Lean.Elab.Command.CommandElabM Unit from do
  let n ← Lean.Elab.Command.liftCoreM <| Lean.realizeGlobalConstNoOverload (Lean.mkIdent (String.toName {{NAME}}))
  let axs ← Lean.collectAxioms n
  Lean.logInfo m!"{{MARKER}}{(Lean.toJson (axs.map (·.toString))).compress}"
