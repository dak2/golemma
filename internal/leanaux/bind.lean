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

/-! `mapN f` applies f across N lists, for CallBatch. -/
def map1 (f : α → β) (a : List α) : List β := a.map f
def map2 (f : α → β → γ) (a : List α) (b : List β) : List γ := List.zipWith f a b
def map3 (f : α → β → γ → δ) : List α → List β → List γ → List δ
  | x :: a, y :: b, z :: c => f x y z :: map3 f a b c
  | _, _, _ => []
def map4 (f : α → β → γ → δ → ε) : List α → List β → List γ → List δ → List ε
  | x :: a, y :: b, z :: c, w :: d => f x y z w :: map4 f a b c d
  | _, _, _, _ => []

def decode (α : Type) [FromJson α] (s : String) : Except String α :=
  Json.parse s >>= fromJson?
end GolemmaBind
