open Lean Elab Command in
#eval show CommandElabM Unit from do
  let env ← getEnv
  let mut out : Array Json := #[]
  for (n, ci) in env.constants.map₂.toList do
    if n.isInternal || isAuxRecursor env n || isNoConfusion env n || env.isProjectionFn n then continue
    if ci matches .recInfo _ | .ctorInfo _ then continue
    let some r ← findDeclarationRanges? n | continue
    if r.range.pos.line < {{FROM}} || r.range.pos.line > {{TO}} then continue
    let axs ← collectAxioms n
    out := out.push <| Json.mkObj [("name", toJson n.toString), ("line", toJson r.range.pos.line),
      ("column", toJson r.range.pos.column), ("axioms", toJson (axs.map (·.toString)))]
  logInfo m!"{{MARKER}}{(Json.arr out).compress}"
