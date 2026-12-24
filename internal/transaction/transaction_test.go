package transaction

import (
	"bytes"
	"crypto/sha3"
	"encoding/binary"
	"reflect"
	"testing"

	"galben.org/node/internal/identity"
	"galben.org/node/internal/monetary"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func examples(k identity.PublicKey) []Transaction {
	one := monetary.Amount{15: 1}
	a := identity.DeriveAddress(k)
	r := Recipient{identity.Address{1}, one}
	rs := []Recipient{r, {identity.Address{2}, one}}
	return []Transaction{
		must(NewTransfer(123, k, r, one)), must(NewFeePayment(Recipient{RecipientAddress: r.RecipientAddress})),
		must(NewBlockSubsidy(r)), must(NewStakeDeposit(k, one, one)), must(NewGenesisIssuance()),
		must(NewGenesisWithdrawal(123, [HashSize]byte{3}, r)), must(NewAddressTransfer(123, a, r, one)),
		must(NewBatchTransfer(123, k, rs, one)), must(NewBatchAddressTransfer(123, a, rs, one)),
	}
}

func TestAllTransactions(t *testing.T) {
	sk := must(identity.GenerateKey())
	pk := sk.PublicKey()
	ctx := Context{ChainID: [32]byte{9}, PreviousBlockHash: [64]byte{8}, PublicKey: identity.PublicKey{7}, ActivationTimestamp: 300}
	txs := examples(pk)
	sizes := []int{7309, 66, 66, 7253, 34, 122, 4765, 7375, 4831}
	if got := must(TotalFees(txs)); got != (monetary.Amount{15: 5}) {
		t.Fatal(got)
	}
	for i, tx := range txs {
		kind := uint8(i + 1)
		id := must(ctx.Hash(tx))
		signed := kind == 1 || kind == 4 || kind >= 7
		if signed {
			if err := ctx.Sign(tx, sk); err != nil {
				t.Fatal(err)
			}
			if must(ctx.Hash(tx)) != id {
				t.Fatal("signature changed identifier")
			}
			if err := ctx.Verify(tx, pk); err != nil {
				t.Fatal(err)
			}
			altered := ctx
			altered.ChainID[0]++
			if altered.Verify(tx, pk) == nil {
				t.Fatal("wrong network")
			}
		} else if ctx.Sign(tx, sk) != ErrUnsigned {
			t.Fatal("unsigned type", kind)
		}
		wire := must(Marshal(tx))
		if len(wire) != sizes[i] || wire[0] != 1 || wire[1] != kind {
			t.Fatal(kind, len(wire))
		}
		decoded := must(Unmarshal(wire))
		if !reflect.DeepEqual(decoded, tx) {
			t.Fatal("round trip", kind)
		}
		if signed && ctx.Verify(decoded, pk) != nil {
			t.Fatal("decoded signature", kind)
		}
		end := len(wire)
		if signed {
			end -= 4627
		}
		var preimage []byte
		if kind != 2 && kind != 3 {
			preimage = append(preimage, ctx.ChainID[:]...)
		}
		if kind == 4 {
			preimage = append(preimage, ctx.PreviousBlockHash[:]...)
			preimage = append(preimage, ctx.PublicKey[:]...)
		}
		preimage = append(preimage, wire[:end]...)
		if kind >= 2 && kind <= 4 {
			preimage = binary.BigEndian.AppendUint64(preimage, 300)
		}
		if sha3.Sum384(preimage) != id {
			t.Fatal("identifier", kind)
		}
		if !bytes.Equal(must(ctx.MerkleData(tx)), bytes.Join([][]byte{wire[:end], id[:], wire[end:]}, nil)) {
			t.Fatal("Merkle data", kind)
		}
		for _, invalid := range [][]byte{wire[:len(wire)-1], append(bytes.Clone(wire), 0), {2, kind}, {1, 0xff}} {
			if _, err := Unmarshal(invalid); err == nil {
				t.Fatal("malformed frame", kind)
			}
		}
		if signed {
			wire[len(wire)-1] ^= 1
			if ctx.Verify(must(Unmarshal(wire)), pk) == nil {
				t.Fatal("altered signature", kind)
			}
		}
	}
	deposit := txs[3]
	changed := ctx
	changed.ActivationTimestamp++
	if must(changed.Hash(deposit)) == must(ctx.Hash(deposit)) || changed.Verify(deposit, pk) != nil {
		t.Fatal("activation binding")
	}
	changed.PreviousBlockHash[0]++
	if changed.Verify(deposit, pk) == nil {
		t.Fatal("parent binding")
	}
	changed = ctx
	changed.PublicKey[0]++
	if changed.Verify(deposit, pk) == nil {
		t.Fatal("producer binding")
	}
}

func TestRules(t *testing.T) {
	for _, tc := range []struct {
		fee string
		ok  bool
	}{{"0", false}, {"0.00000001", true}, {"0.00010000", true}, {"0.00010001", false}} {
		if ValidFee(must(monetary.ParseGLB(tc.fee))) != tc.ok {
			t.Fatal(tc)
		}
	}
	txs := examples(identity.PublicKey{1})
	if ValidateStandalone(txs[0], 63) != nil || ValidateStandalone(txs[0], 62) == nil || ValidateStandalone(txs[1], 200) == nil {
		t.Fatal("clock limit")
	}
	if ValidateInBlock(txs[5], 122) == nil || ValidateInBlock(txs[5], 123) != nil {
		t.Fatal("block timestamp")
	}
	tx := txs[8].(*BatchAddressTransfer)
	wire := must(Marshal(tx))
	for _, count := range []uint16{0, 1, 101, 65535} {
		binary.BigEndian.PutUint16(wire[58:], count)
		if _, err := Unmarshal(wire); err == nil {
			t.Fatal(count)
		}
	}
	tx.Recipients[1] = tx.Recipients[0]
	if ValidateBasic(tx) == nil {
		t.Fatal("duplicate recipient")
	}
	tx.Recipients[1].RecipientAddress = tx.SenderAddress
	if ValidateBasic(tx) == nil {
		t.Fatal("self payment")
	}
	var nilTx *Transfer
	if ValidateBasic(nilTx) == nil {
		t.Fatal("nil transaction")
	}
	rs := make([]Recipient, 100)
	for i := range rs {
		rs[i] = Recipient{identity.Address{byte(i + 1)}, monetary.Amount{15: 1}}
	}
	batch := must(NewBatchTransfer(1, identity.PublicKey{1}, rs, monetary.Amount{15: 1}))
	rs[0] = Recipient{}
	if len(must(Marshal(batch))) != 13647 {
		t.Fatal("batch size or aliasing")
	}
}

func FuzzDecode(f *testing.F) {
	for _, tx := range examples(identity.PublicKey{1}) {
		f.Add(must(Marshal(tx)))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		tx, err := Unmarshal(data)
		if err == nil && !bytes.Equal(must(Marshal(tx)), data) {
			t.Fatal("non-canonical encoding")
		}
	})
}
