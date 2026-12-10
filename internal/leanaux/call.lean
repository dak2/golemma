#eval match (do
{{DECODE}}  pure ({{FUNC}}{{ARGS}}) : Except String _) with
  | .ok v => IO.println ("{{MARKER}}" ++ (Lean.toJson v).compress)
  | .error e => throw (IO.userError ("golemma: argument does not decode: " ++ e))
