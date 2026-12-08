package lean

import (
	"bytes"
	"errors"
	"fmt"
	"math/big"
)

// Nat is Lean's Nat without the uint64 limit. The zero value is 0.
type Nat struct{ x *big.Int }

// Int is Lean's Int without the int64 limit. The zero value is 0.
type Int struct{ x *big.Int }

// NewNat returns x as a Nat. It returns an error if x is negative.
func NewNat(x *big.Int) (Nat, error) {
	if x.Sign() < 0 {
		return Nat{}, fmt.Errorf("lean: negative Nat %s", x)
	}
	return Nat{new(big.Int).Set(x)}, nil
}

// NewInt returns x as an Int.
func NewInt(x *big.Int) Int { return Int{new(big.Int).Set(x)} }

// Big returns a copy of n.
func (n Nat) Big() *big.Int { return bigOf(n.x) }

// Big returns a copy of i.
func (i Int) Big() *big.Int { return bigOf(i.x) }

func (n Nat) String() string { return bigOf(n.x).String() }
func (i Int) String() string { return bigOf(i.x).String() }

func (Nat) LeanType() string { return "Nat" }
func (Int) LeanType() string { return "Int" }

func (n Nat) MarshalJSON() ([]byte, error) { return bigOf(n.x).MarshalJSON() }
func (i Int) MarshalJSON() ([]byte, error) { return bigOf(i.x).MarshalJSON() }

func (n *Nat) UnmarshalJSON(b []byte) error {
	x, err := unmarshalBig(b)
	if err != nil {
		return err
	}
	if x.Sign() < 0 {
		return errors.New("lean: negative Nat")
	}
	n.x = x
	return nil
}

func (i *Int) UnmarshalJSON(b []byte) error {
	x, err := unmarshalBig(b)
	if err != nil {
		return err
	}
	i.x = x
	return nil
}

func bigOf(x *big.Int) *big.Int {
	if x == nil {
		return new(big.Int)
	}
	return new(big.Int).Set(x)
}

func unmarshalBig(b []byte) (*big.Int, error) {
	// Not big.Int.UnmarshalJSON: it accepts null as a no-op, which would
	// leave a missing value as 0.
	if bytes.Equal(b, []byte("null")) {
		return nil, errors.New("lean: null is not an integer")
	}
	x, ok := new(big.Int).SetString(string(b), 10)
	if !ok {
		return nil, fmt.Errorf("lean: %s is not an integer", b)
	}
	return x, nil
}
