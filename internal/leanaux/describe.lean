namespace GolemmaDescribe
open Lean Meta

partial def constNames (j : Json) : Array String :=
  let n := (j.getObjValAs? String "name").toOption.toArray
  let args := ((j.getObjValAs? (Array Json) "args").toOption.getD #[]).flatMap constNames
  n ++ args

def run (roots funcs : Array Name) (leaves : Array String) : MetaM Json := do
  let env ← getEnv
  let mut seen : NameSet := {}
  let mut queue := roots
  let mut sigs := #[]
  for f in funcs do
    let sig ← try GolemmaBind.signature f
      catch e => throwError "{f}: {e.toMessageData}"
    for t in (sig.getObjValD "params").getArr?.toOption.getD #[] |>.push (sig.getObjValD "result") do
      for k in constNames t do
        unless leaves.contains k do queue := queue.push k.toName
    sigs := sigs.push sig
  let mut out := #[]
  let mut i := 0
  while i < queue.size do
    let n := queue[i]!
    i := i + 1
    if seen.contains n then continue
    seen := seen.insert n
    let some (.inductInfo info) := env.find? n
      | throwError "golemma: {n} is not a structure or inductive type"
    unless info.numParams == 0 && info.numIndices == 0 && info.levelParams.isEmpty do
      throwError "golemma: {n} has parameters, indices or universe parameters"
    unless isStructure env n do
      let mut ctors := #[]
      for c in info.ctors do
        let (args, named) ← forallTelescopeReducing (← getConstInfoCtor c).type fun xs _ => do
          let mut args := #[]
          let mut named := true
          for x in xs do
            let d ← x.fvarId!.getDecl
            let t ← try GolemmaBind.typeTree d.type
              catch e => throwError "{c}: {e.toMessageData}"
            -- Not just the name: Lean's derived ToJson writes named arguments
            -- only when every argument has a name.
            named := named && !d.userName.hasMacroScopes
            args := args.push <| Json.mkObj [("name", toJson d.userName.eraseMacroScopes.toString), ("type", t)]
          return (args, named)
        for a in args do
          for k in constNames (a.getObjValD "type") do
            unless leaves.contains k do queue := queue.push k.toName
        ctors := ctors.push <| Json.mkObj [("name", toJson c.getString!), ("named", toJson named),
          ("args", Json.arr args)]
      out := out.push <| Json.mkObj [("name", toJson n.toString), ("kind", "inductive"),
        ("ctors", Json.arr ctors)]
      continue
    let mut fields := #[]
    for f in getStructureFieldsFlattened env n (includeSubobjectFields := false) do
      let t ← try
          withLocalDeclD `x (mkConst n) fun x => do
            GolemmaBind.typeTree (← inferType (← mkProjection x f))
        catch e => throwError "{n}.{f}: {e.toMessageData}"
      for c in constNames t do
        unless leaves.contains c do queue := queue.push c.toName
      fields := fields.push <| Json.mkObj [("name", toJson f.toString), ("type", t)]
    out := out.push <| Json.mkObj [("name", toJson n.toString), ("kind", "structure"),
      ("fields", Json.arr fields)]
  return Json.mkObj [("types", Json.arr out), ("funcs", Json.arr sigs)]
end GolemmaDescribe

open Lean Elab Command in
#eval show CommandElabM Unit from do
  let resolve (ns : Array Name) := ns.mapM fun n => liftCoreM <| realizeGlobalConstNoOverload (mkIdent n)
  let out ← liftTermElabM <| GolemmaDescribe.run (← resolve #[{{NAMES}}]) (← resolve #[{{FUNCS}}]) #[{{LEAVES}}]
  logInfo m!"{{MARKER}}{out.compress}"
