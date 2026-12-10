package lean

import (
	"encoding/json"
	"strconv"
)

// UInt64 is Lean's UInt64. Lean writes it as a decimal string.
type UInt64 uint64

// USize is Lean's USize on a 64-bit platform. Lean writes it as a decimal
// string.
type USize uint64

func (UInt64) LeanType() string { return "UInt64" }
func (USize) LeanType() string  { return "USize" }

func (u UInt64) MarshalJSON() ([]byte, error) { return marshalDecimal(uint64(u)) }
func (u USize) MarshalJSON() ([]byte, error)  { return marshalDecimal(uint64(u)) }

func (u *UInt64) UnmarshalJSON(b []byte) error { return unmarshalDecimal(b, (*uint64)(u)) }
func (u *USize) UnmarshalJSON(b []byte) error  { return unmarshalDecimal(b, (*uint64)(u)) }

func marshalDecimal(u uint64) ([]byte, error) {
	return strconv.AppendQuote(nil, strconv.FormatUint(u, 10)), nil
}

func unmarshalDecimal(b []byte, u *uint64) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return err
	}
	*u = v
	return nil
}
