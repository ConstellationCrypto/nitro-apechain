package arbosState

import (
	"math/big"
	"testing"

	"github.com/holiman/uint256"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/state"
	"github.com/ethereum/go-ethereum/core/tracing"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/params"

	"github.com/offchainlabs/nitro/cmd/chaininfo"
)

const apeChainMainnetID = 33139

func configWithChainID(chainID uint64) *params.ChainConfig {
	config := chaininfo.ArbitrumDevTestChainConfig()
	config.ChainID = new(big.Int).SetUint64(chainID)
	return config
}

// newFixState returns a state for the mainnet chain ID whose burn account
// holds the given balance.
func newFixState(balance *uint256.Int) (*ArbosState, *state.StateDB, *params.ChainConfig) {
	config := configWithChainID(apeChainMainnetID)
	arbState, statedb := NewArbosMemoryBackedArbOSStateWithConfig(config)
	account := selfDestructDebtJournalFixes[apeChainMainnetID].burns[0].account
	statedb.AddBalance(account, balance, tracing.BalanceChangeUnspecified)
	return arbState, statedb, config
}

func fixIsActive(t *testing.T, arbState *ArbosState) bool {
	t.Helper()
	active, err := arbState.selfDestructDebtJournal.Get()
	Require(t, err)
	return active != 0
}

func TestSelfDestructDebtJournalFixActivation(t *testing.T) {
	fix := selfDestructDebtJournalFixes[apeChainMainnetID]
	burn := fix.burns[0]
	arbState, statedb, config := newFixState(burn.balance)
	deltaBefore := new(big.Int).Set(statedb.GetUnexpectedBalanceDelta())

	Require(t, arbState.ActivateSelfDestructDebtJournalFixIfNecessary(fix.block-1, fix.parentHash, statedb, config))
	if got := statedb.GetBalance(burn.account); !got.Eq(burn.balance) {
		Fail(t, "balance before the activation block:", got, "want", burn.balance)
	}
	if fixIsActive(t, arbState) {
		Fail(t, "flag set before the activation block")
	}

	Require(t, arbState.ActivateSelfDestructDebtJournalFixIfNecessary(fix.block, fix.parentHash, statedb, config))
	if got := statedb.GetBalance(burn.account); !got.IsZero() {
		Fail(t, "balance after activation:", got, "want 0")
	}
	if !fixIsActive(t, arbState) {
		Fail(t, "flag not set after activation")
	}
	// The burn is an expected one, so it leaves the delta where it was.
	if got := statedb.GetUnexpectedBalanceDelta(); got.Cmp(deltaBefore) != 0 {
		Fail(t, "unexpected balance delta after activation:", got, "want", deltaBefore)
	}

	// Later blocks neither burn again nor fail.
	statedb.AddBalance(burn.account, burn.balance, tracing.BalanceChangeUnspecified)
	Require(t, arbState.ActivateSelfDestructDebtJournalFixIfNecessary(fix.block+1, common.Hash{}, statedb, config))
	if got := statedb.GetBalance(burn.account); !got.Eq(burn.balance) {
		Fail(t, "balance after a later block:", got, "want", burn.balance)
	}
}

func TestSelfDestructDebtJournalFixRejectsOtherState(t *testing.T) {
	fix := selfDestructDebtJournalFixes[apeChainMainnetID]
	burn := fix.burns[0]

	expectError := func(name string, balance *uint256.Int, blockNumber uint64, parentHash common.Hash, activateFirst bool) {
		t.Helper()
		arbState, statedb, config := newFixState(balance)
		if activateFirst {
			Require(t, arbState.selfDestructDebtJournal.Set(1))
		}
		wasActive := fixIsActive(t, arbState)
		err := arbState.ActivateSelfDestructDebtJournalFixIfNecessary(blockNumber, parentHash, statedb, config)
		if err == nil {
			Fail(t, name+": no error")
		}
		if got := statedb.GetBalance(burn.account); !got.Eq(balance) {
			Fail(t, name+": balance changed to", got)
		}
		if fixIsActive(t, arbState) != wasActive {
			Fail(t, name+": flag changed")
		}
	}

	otherParent := common.HexToHash("0x01")
	more := new(uint256.Int).AddUint64(burn.balance, 1)
	less := new(uint256.Int).SubUint64(burn.balance, 1)

	expectError("wrong parent", burn.balance, fix.block, otherParent, false)
	expectError("larger balance", more, fix.block, fix.parentHash, false)
	expectError("smaller balance", less, fix.block, fix.parentHash, false)
	expectError("zero balance", new(uint256.Int), fix.block, fix.parentHash, false)
	expectError("already active", burn.balance, fix.block, fix.parentHash, true)
	expectError("activation block skipped", burn.balance, fix.block+1, fix.parentHash, false)
}

func TestSelfDestructDebtJournalFixOtherChain(t *testing.T) {
	fix := selfDestructDebtJournalFixes[apeChainMainnetID]
	burn := fix.burns[0]

	config := chaininfo.ArbitrumDevTestChainConfig()
	arbState, statedb := NewArbosMemoryBackedArbOSStateWithConfig(config)
	statedb.AddBalance(burn.account, burn.balance, tracing.BalanceChangeUnspecified)

	for _, blockNumber := range []uint64{fix.block, fix.block + 1} {
		Require(t, arbState.ActivateSelfDestructDebtJournalFixIfNecessary(blockNumber, fix.parentHash, statedb, config))
		if got := statedb.GetBalance(burn.account); !got.Eq(burn.balance) {
			Fail(t, "balance on another chain:", got, "want", burn.balance)
		}
		if fixIsActive(t, arbState) {
			Fail(t, "flag set on another chain")
		}
	}
}

// revertedSelfDestructOfDelegate delegates the parent's yield to a child, then
// creates, self-destructs and reverts the child. It returns the child's balance.
func revertedSelfDestructOfDelegate(statedb *state.StateDB, funds *uint256.Int) *uint256.Int {
	parent := common.HexToAddress("0x1000000000000000000000000000000000000001")
	child := common.HexToAddress("0x1000000000000000000000000000000000000002")

	statedb.SetFlags(parent, types.YieldDisabled, nil)
	statedb.AddBalance(parent, funds, tracing.BalanceChangeUnspecified)
	statedb.SetFlags(parent, types.YieldDelegated, &child)

	// Same order as evm.create followed by opSelfdestruct6780.
	snap := statedb.Snapshot()
	statedb.CreateContract(child)
	statedb.SetFlags(child, types.YieldDisabled, nil)
	bal := statedb.GetBalance(child)
	statedb.AddBalance(parent, bal, tracing.BalanceIncreaseSelfdestruct)
	statedb.SubBalance(child, bal, tracing.BalanceDecreaseSelfdestruct)
	statedb.SelfDestruct(child)
	statedb.RevertToSnapshot(snap)

	return statedb.GetBalance(child)
}

// The flag ArbOS writes must be the one geth reads.
func TestSelfDestructDebtJournalFixFlagReachesGeth(t *testing.T) {
	fix := selfDestructDebtJournalFixes[apeChainMainnetID]
	funds := uint256.NewInt(5_000_000_000_000_000_000)

	_, before, _ := newFixState(fix.burns[0].balance)
	if got := revertedSelfDestructOfDelegate(before, funds); !got.Eq(funds) {
		Fail(t, "delegate balance before activation:", got, "want", funds)
	}

	arbState, after, config := newFixState(fix.burns[0].balance)
	Require(t, arbState.ActivateSelfDestructDebtJournalFixIfNecessary(fix.block, fix.parentHash, after, config))
	if got := revertedSelfDestructOfDelegate(after, funds); !got.IsZero() {
		Fail(t, "delegate balance after activation:", got, "want 0")
	}
}
