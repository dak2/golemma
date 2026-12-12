namespace GolemmaBind
open Lean Meta

partial def typeTree (e : Expr) : MetaM Json := do
  let e ← whnfR e
  let .const n _ := e.getAppFn | throwError "golemma: unsupported type {e}"
  let args ← e.getAppArgs.mapM typeTree
  return Json.mkObj [("name", toJson n.toString), ("args", Json.arr args)]

def signature (n : Name) : MetaM Json := do
  forallTelescopeReducing (← getConstInfo n).type fun xs r => do
    let mut ps := #[]
    for x in xs do
      let d ← x.fvarId!.getDecl
      unless d.binderInfo.isExplicit do
        throwError "golemma: {n} has a non-explicit parameter {d.userName}"
      ps := ps.push (← typeTree d.type)
    return Json.mkObj [("params", Json.arr ps), ("result", ← typeTree r)]

/-- Resolves n in the caller's scope. The caller must not `open Lean`, or a
user's State would resolve to Lean.Elab.Command.State. -/
def resolve (n : Name) : Elab.Command.CommandElabM Name :=
  Elab.Command.liftCoreM <| realizeGlobalConstNoOverload (mkIdent n)

def decode (α : Type) [FromJson α] (s : String) : Except String α :=
  Json.parse s >>= fromJson?
end GolemmaBind
