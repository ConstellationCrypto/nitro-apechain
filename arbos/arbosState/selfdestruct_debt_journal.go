package arbosState

import (
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

// selfDestructDebtJournalActivation is a one-time state change for one chain.
// In the first block at or after timestamp, ArbOS burns the listed balances
// and sets the flag that makes geth journal the Debt reset in SelfDestruct.
type selfDestructDebtJournalActivation struct {
	timestamp uint64
	burn      []common.Address
}

var selfDestructDebtJournalActivations = map[uint64]selfDestructDebtJournalActivation{
	// ApeChain mainnet
	33139: {
		timestamp: 1796238000,
		burn: []common.Address{
			common.HexToAddress("0x484651FFAcF3f43fC4861b4190b880a4e15f3DB7"),
		},
	},
}

func (state *ArbosState) ActivateSelfDestructDebtJournalIfNecessary(
	currentTimestamp uint64, stateDB vm.StateDB, chainConfig *params.ChainConfig,
) error {
	activation, ok := selfDestructDebtJournalActivations[chainConfig.ChainID.Uint64()]
	if !ok || currentTimestamp < activation.timestamp {
		return nil
	}
	active, err := state.selfDestructDebtJournal.Get()
	if err != nil || active != 0 {
		return err
	}
	for _, account := range activation.burn {
		balance := stateDB.GetBalance(account)
		if balance.IsZero() {
			continue
		}
		stateDB.ExpectBalanceBurn(balance.ToBig())
		stateDB.SubBalance(account, balance, tracing.BalanceChangeUnspecified)
	}
	return state.selfDestructDebtJournal.Set(1)
}
