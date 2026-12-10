namespace GolemmaFloat
-- Lean's own ToJson Float rounds to 6 digits; this writes the exact value.
def toJsonExact (x : Float) : Lean.Json :=
  if x.isNaN then "NaN"
  else if x.isInf then (if x > 0 then "Infinity" else "-Infinity")
  else
    let bits := x.toBits
    let e := ((bits >>> 52) &&& 0x7FF).toNat
    let f := (bits &&& 0xFFFFFFFFFFFFF).toNat
    let mag : Nat := if e == 0 then f else f + 2 ^ 52
    let m : Int := if bits >>> 63 == 1 then -(mag : Int) else mag
    let ex : Int := if e == 0 then -1074 else (e : Int) - 1075
    -- Not ⟨0, e⟩: v4.36 prints it as invalid JSON like "0.e-1064". -0.0 becomes 0: JsonNumber has no -0.
    if m == 0 then .num 0
    else if ex ≥ 0 then .num ⟨m * 2 ^ ex.toNat, 0⟩ else .num ⟨m * 5 ^ (-ex).toNat, (-ex).toNat⟩
instance (priority := high) instToJsonFloat : Lean.ToJson Float := ⟨toJsonExact⟩
end GolemmaFloat
