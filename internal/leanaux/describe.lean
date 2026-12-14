namespace GolemmaDescribe
open Lean Meta

partial def constNames (j : Json) : Array String :=
  let n := (j.getObjValAs? String "name").toOption.toArray
  let args := ((j.getObjValAs? (Array Json) "args").toOption.getD #[]).flatMap constNames
  n ++ args

def leaves : Array String := #[{{LEAVES}}]

/-- The user types roots reach, roots first, as their names and descriptions. -/
def closure (roots : Array Name) : MetaM (Array (Name × Json)) := do
  let env ← getEnv
  let mut seen : NameSet := {}
  let mut queue := roots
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
      out := out.push (n, Json.mkObj [("name", toJson n.toString), ("kind", "inductive"),
        ("ctors", Json.arr ctors)])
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
    out := out.push (n, Json.mkObj [("name", toJson n.toString), ("kind", "structure"),
      ("fields", Json.arr fields)])
  return out

/-- FNV-1a: stable across Lean versions, unlike `hash`. -/
def fnv1a (s : String) : String :=
  let h := s.toUTF8.foldl (fun (h : UInt64) b => (h ^^^ b.toUInt64) * 0x100000001b3) 0xcbf29ce484222325
  let d := Nat.toDigits 16 h.toNat
  String.mk (List.replicate (16 - d.length) '0' ++ d)

/-- The fingerprint of n and every type it reaches. -/
def shape (n : Name) : MetaM String := do
  return fnv1a (Json.arr ((← closure #[n]).map (·.2))).compress

/-- The doc comment of n, or "". -/
def doc (n : Name) : MetaM String :=
  return (← findSimpleDocString? (← getEnv) n).getD ""

/-- The doc comments of n and its fields or constructors, keyed by their
names, n's own under "". Not in closure: a comment edit would change shape. -/
def docs (n : Name) : MetaM Json := do
  let env ← getEnv
  let mut ds := #[("", toJson (← doc n))]
  if isStructure env n then
    for f in getStructureFieldsFlattened env n (includeSubobjectFields := false) do
      let d ← match (findField? env n f).bind (getProjFnForField? env · f) with
        | some p => doc p
        | none => pure ""
      ds := ds.push (f.toString, toJson d)
  else if let some (.inductInfo info) := env.find? n then
    for c in info.ctors do
      ds := ds.push (c.getString!, toJson (← doc c))
  return Json.mkObj ds.toList

/-- The types roots and the signatures of funcs, with the user types they reach. -/
def run (roots funcs : Array Name) : MetaM Json := do
  let mut queue := roots
  let mut sigs := #[]
  for f in funcs do
    let sig ← try GolemmaBind.signature f
      catch e => throwError "{f}: {e.toMessageData}"
    for t in (sig.getObjValD "params").getArr?.toOption.getD #[] |>.push (sig.getObjValD "result") do
      for k in constNames t do
        unless leaves.contains k do queue := queue.push k.toName
    sigs := sigs.push (sig.setObjVal! "doc" (toJson (← doc f)))
  let types ← (← closure queue).mapM fun (n, j) => return (j.setObjVal! "shape" (toJson (← shape n))).setObjVal! "docs" (← docs n)
  return Json.mkObj [("types", Json.arr types), ("funcs", Json.arr sigs)]
/-- Reports for golemma gen. -/
def gen (names funcs : Array Name) : Elab.Command.CommandElabM Json := do
  let resolve := Array.mapM GolemmaBind.resolve
  Elab.Command.liftTermElabM <| run (← resolve names) (← resolve funcs)

/-- The signature of n with the shapes of the types shapes, null where Lean
cannot describe one. -/
def signature (n : Name) (shapes : Array Name) : Elab.Command.CommandElabM Json := do
  let n ← GolemmaBind.resolve n
  Elab.Command.liftTermElabM do
    let ss ← shapes.mapM fun s => try return toJson (← shape s) catch _ => return Json.null
    return (← GolemmaBind.signature n).setObjVal! "shapes" (Json.arr ss)
end GolemmaDescribe
