open Lean Elab Command in
#eval show CommandElabM Unit from do
  let n ← liftCoreM <| realizeGlobalConstNoOverload (mkIdent `{{NAME}})
  let shapes ← liftTermElabM <| #[{{SHAPES}}].mapM fun s =>
    try return toJson (← GolemmaDescribe.shape s) catch _ => return Json.null
  let sig ← liftTermElabM (GolemmaBind.signature n)
  logInfo m!"{{MARKER}}{(sig.setObjVal! "shapes" (Json.arr shapes)).compress}"
