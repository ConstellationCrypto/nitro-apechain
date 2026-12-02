package arbosState

import (
	"errors"
	"fmt"

	"github.com/holiman/uint256"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/ethereum/go-ethereum/params"
)

// selfDestructDebtJournalFix is a one-time state change for one chain. In
// block, which must be built on parentHash, ArbOS burns the listed balances
// and sets the flag that makes geth journal the Debt reset in SelfDestruct.
type selfDestructDebtJournalFix struct {
	block      uint64
	parentHash common.Hash
	burns      []balanceBurn
}

// balanceBurn removes exactly balance from account. Any other balance is an error.
type balanceBurn struct {
	account common.Address
	balance *uint256.Int
}

var selfDestructDebtJournalFixes = map[uint64]selfDestructDebtJournalFix{
	// ApeChain mainnet
	33139: {
		block:      56535992,
		parentHash: common.HexToHash("0xf6c0907d539f454e2758417f2a5a5babd34c13ca5614a401b367cd4e7e0f143a"),
		burns: []balanceBurn{{
			account: common.HexToAddress("0x484651FFAcF3f43fC4861b4190b880a4e15f3DB7"),
			balance: uint256.MustFromDecimal("130438140534285893267667453"),
		}},
	},
}

// ActivateSelfDestructDebtJournalFixIfNecessary returns an error when the
// chain is not in the state the fix was written for. The caller must fail the
// block on it.
func (state *ArbosState) ActivateSelfDestructDebtJournalFixIfNecessary(
	blockNumber uint64, parentHash common.Hash, stateDB vm.StateDB, chainConfig *params.ChainConfig,
) error {
	if !chainConfig.ChainID.IsUint64() {
		return nil
	}
	fix, ok := selfDestructDebtJournalFixes[chainConfig.ChainID.Uint64()]
	if !ok || blockNumber < fix.block {
		return nil
	}
	active, err := state.selfDestructDebtJournal.Get()
	if err != nil {
		return err
	}
	if blockNumber > fix.block {
		if active == 0 {
			return fmt.Errorf("SelfDestruct Debt journal fix is not active at block %v, after its activation block %v", blockNumber, fix.block)
		}
		return nil
	}
	if active != 0 {
		return errors.New("SelfDestruct Debt journal fix is already active at its activation block")
	}
	if parentHash != fix.parentHash {
		return fmt.Errorf("SelfDestruct Debt journal fix: parent of block %v is %v, want %v", blockNumber, parentHash, fix.parentHash)
	}
	for _, burn := range fix.burns {
		if balance := stateDB.GetBalance(burn.account); !balance.Eq(burn.balance) {
			return fmt.Errorf("SelfDestruct Debt journal fix: balance of %v is %v, want %v", burn.account, balance, burn.balance)
		}
	}
	for _, burn := range fix.burns {
		stateDB.ExpectBalanceBurn(burn.balance.ToBig())
		stateDB.SubBalance(burn.account, burn.balance, tracing.BalanceChangeUnspecified)
	}
	return state.selfDestructDebtJournal.Set(1)
}
