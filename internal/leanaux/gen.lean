open Lean Elab Command in
#eval show CommandElabM Unit from do
  let resolve (ns : Array Name) := ns.mapM fun n => liftCoreM <| realizeGlobalConstNoOverload (mkIdent n)
  let out ← liftTermElabM <| GolemmaDescribe.run (← resolve #[{{NAMES}}]) (← resolve #[{{FUNCS}}])
  logInfo m!"{{MARKER}}{out.compress}"
