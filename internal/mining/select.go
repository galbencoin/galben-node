package mining

import (
	"bytes"
	"math/big"
	"sort"

	"galben.org/node/internal/block"
	"galben.org/node/internal/config"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/monetary"
	"galben.org/node/internal/state"
	"galben.org/node/internal/transaction"
)

type stream struct {
	address    state.Address
	withdrawal bool
}

type payment struct {
	tx transaction.Transaction
	stream
	timestamp  uint64
	fee        state.Amount
	recipients []transaction.Recipient
}

func describe(tx transaction.Transaction) payment {
	var p payment
	p.tx = tx
	switch x := tx.(type) {
	case *transaction.Transfer:
		p.address = identity.DeriveAddress(x.SenderPublicKey)
		p.timestamp = x.Timestamp
		p.fee = x.Fee
		p.recipients = []transaction.Recipient{{RecipientAddress: x.RecipientAddress, Amount: x.Amount}}
	case *transaction.BatchTransfer:
		p.address = identity.DeriveAddress(x.SenderPublicKey)
		p.timestamp = x.Timestamp
		p.fee = x.Fee
		p.recipients = x.Recipients
	case *transaction.GenesisWithdrawal:
		p.address = x.RecipientAddress
		p.timestamp = x.Timestamp
		p.withdrawal = true
	}
	return p
}

func selectBody(v *state.View, entries []transaction.Transaction, stakes block.Body, ts uint64) block.Body {
	slots := block.MaxTransactionsPerBlock - block.RewardPaymentCount - len(stakes)
	return selectSlots(v, entries, stakes, ts, slots)
}

func selectSlots(v *state.View, entries []transaction.Transaction, stakes block.Body, ts uint64, slots int) block.Body {
	const maxPasses = 16
	transfers := make([]payment, 0, min(slots, len(entries)))
	var withdrawals []payment
	reserves := map[state.ID]*big.Int{}
	for _, tx := range entries {
		if transaction.ValidateInBlock(tx, ts, v.Height()+1) != nil {
			continue
		}
		if w, ok := tx.(*transaction.GenesisWithdrawal); ok {
			if len(withdrawals) >= slots {
				continue
			}
			left := reserves[w.GenesisTransactionHash]
			if left == nil {
				n, _ := v.Reserve(w.GenesisTransactionHash)
				left = n.Units()
				reserves[w.GenesisTransactionHash] = left
			}
			if left.Cmp(w.Amount.Units()) < 0 {
				continue
			}
			left.Sub(left, w.Amount.Units())
			withdrawals = append(withdrawals, describe(tx))
		} else if len(transfers) < maxPasses*slots {
			transfers = append(transfers, describe(tx))
		}
	}
	reserved := min(slots, block.MaxTransactionsPerBlock*config.GenesisWithdrawalReservedPercent/100, len(withdrawals))
	selected := make([]payment, 0, min(slots, len(entries)))
	selected = append(selected, withdrawals[:reserved]...)
	withdrawals = withdrawals[reserved:]
	var rejected []payment
	// Each pass consumes new candidates. Retry displaced payments once
	// with the credits supplied by later transfers and withdrawals.
	for pass := 0; pass < maxPasses && len(selected) < slots; pass++ {
		n := min(len(transfers), slots-len(selected))
		selected = append(selected, transfers[:n]...)
		transfers = transfers[n:]
		w := min(len(withdrawals), slots-len(selected))
		selected = append(selected, withdrawals[:w]...)
		withdrawals = withdrawals[w:]
		if n+w == 0 && pass > 0 {
			break
		}
		selected = settle(v, stakes, selected, &rejected)
	}
	if len(selected) < slots && len(rejected) > 0 {
		selected = append(selected, rejected[:min(slots-len(selected), len(rejected))]...)
		selected = settle(v, stakes, selected, nil)
	}
	// Preserve the template order of transfers followed by withdrawals.
	sort.SliceStable(selected, func(i, j int) bool { return !selected[i].withdrawal && selected[j].withdrawal })
	return ordered(stakes, selected)
}

func settle(v *state.View, stakes block.Body, selected []payment, rejected *[]payment) []payment {
	// Net credits before discarding unfunded spends. Removing a spend can
	// invalidate downstream recipients, including members of a payment cycle.
	funds := map[state.Address]*big.Int{}
	balance := func(a state.Address) *big.Int {
		if funds[a] == nil {
			acc := v.Account(a)
			funds[a] = monetary.Sum(acc.AvailableBalance, acc.LockedBalance, acc.ImmatureBalance)
		}
		return funds[a]
	}
	for _, tx := range stakes {
		s := tx.(*transaction.StakeDeposit)
		n := balance(identity.DeriveAddress(s.SenderPublicKey))
		n.Sub(n, monetary.Sum(s.Amount, s.Fee))
	}
	out := map[state.Address][]int{}
	for i, p := range selected {
		n := balance(p.address)
		if p.withdrawal {
			n.Add(n, p.tx.(*transaction.GenesisWithdrawal).Amount.Units())
			continue
		}
		out[p.address] = append(out[p.address], i)
		n.Sub(n, p.fee.Units())
		for _, r := range p.recipients {
			n.Sub(n, r.Amount.Units())
			d := balance(r.RecipientAddress)
			d.Add(d, r.Amount.Units())
		}
	}
	var deficits []state.Address
	for a, n := range funds {
		if n.Sign() < 0 {
			deficits = append(deficits, a)
		}
	}
	sort.Slice(deficits, func(i, j int) bool { return bytes.Compare(deficits[i][:], deficits[j][:]) < 0 })
	for len(deficits) > 0 {
		a := deficits[0]
		deficits = deficits[1:]
		n := funds[a]
		for n.Sign() < 0 && len(out[a]) > 0 {
			last := len(out[a]) - 1
			p := &selected[out[a][last]]
			out[a] = out[a][:last]
			if rejected != nil {
				*rejected = append(*rejected, *p)
			}
			p.tx = nil
			n.Add(n, p.fee.Units())
			for _, r := range p.recipients {
				n.Add(n, r.Amount.Units())
				d := funds[r.RecipientAddress]
				d.Sub(d, r.Amount.Units())
				if d.Sign() < 0 {
					deficits = append(deficits, r.RecipientAddress)
				}
			}
		}
	}
	kept := selected[:0]
	for _, p := range selected {
		if p.tx != nil {
			kept = append(kept, p)
		}
	}
	return kept
}

func ordered(stakes block.Body, selected []payment) block.Body {
	// Reorder only the positions sharing a replay history.
	positions := map[stream][]int{}
	result := make(block.Body, len(stakes), len(stakes)+len(selected))
	copy(result, stakes)
	for _, p := range selected {
		if p.tx != nil {
			positions[p.stream] = append(positions[p.stream], len(result))
			result = append(result, p.tx)
		}
	}
	for _, indexes := range positions {
		if len(indexes) < 2 {
			continue
		}
		group := make([]payment, len(indexes))
		for i, j := range indexes {
			group[i] = describe(result[j])
		}
		sort.Slice(group, func(i, j int) bool { return group[i].timestamp < group[j].timestamp })
		for i, j := range indexes {
			result[j] = group[i].tx
		}
	}
	return result
}
