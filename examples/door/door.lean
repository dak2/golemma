import Lean

/-- A door that can be locked with a numeric code. -/
inductive State where
  | closed
  | opened
  /-- Locked; only unlock with the same code closes it. -/
  | locked (code : Nat)
deriving Lean.ToJson, Lean.FromJson, DecidableEq

/-- What a user does to the door. -/
inductive Event where
  | push
  | pull
  | lock (code : Nat)
  | unlock (code : Nat)
deriving Lean.ToJson, Lean.FromJson

/-- The state after an event. An event that does not apply leaves the state
  unchanged. -/
def step : State → Event → State
  | .closed, .pull => .opened
  | .opened, .push => .closed
  | .closed, .lock c => .locked c
  | .locked c, .unlock c' => if c = c' then .closed else .locked c
  | s, _ => s

/-- A locked door never opens in one step. -/
theorem locked_stays_shut (c : Nat) (e : Event) : step (.locked c) e ≠ .opened := by
  cases e <;> simp [step]
  split <;> simp
