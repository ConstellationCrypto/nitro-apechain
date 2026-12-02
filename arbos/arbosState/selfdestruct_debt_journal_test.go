package arbosState

import (
	"math"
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

func TestSelfDestructDebtJournalActivation(t *testing.T) {
	activation := selfDestructDebtJournalActivations[apeChainMainnetID]
	account := activation.burn[0]
	funds := uint256.NewInt(1_000_000_000_000)

	config := configWithChainID(apeChainMainnetID)
	arbState, statedb := NewArbosMemoryBackedArbOSStateWithConfig(config)
	statedb.AddBalance(account, funds, tracing.BalanceChangeUnspecified)
	deltaBefore := new(big.Int).Set(statedb.GetUnexpectedBalanceDelta())

	Require(t, arbState.ActivateSelfDestructDebtJournalIfNecessary(activation.timestamp-1, statedb, config))
	if got := statedb.GetBalance(account); !got.Eq(funds) {
		Fail(t, "balance before the activation timestamp:", got, "want", funds)
	}
	active, err := arbState.selfDestructDebtJournal.Get()
	Require(t, err)
	if active != 0 {
		Fail(t, "flag set before the activation timestamp")
	}

	Require(t, arbState.ActivateSelfDestructDebtJournalIfNecessary(activation.timestamp, statedb, config))
	if got := statedb.GetBalance(account); !got.IsZero() {
		Fail(t, "balance after activation:", got, "want 0")
	}
	active, err = arbState.selfDestructDebtJournal.Get()
	Require(t, err)
	if active == 0 {
		Fail(t, "flag not set after activation")
	}
	// The burn is an expected one, so it leaves the delta where it was.
	if got := statedb.GetUnexpectedBalanceDelta(); got.Cmp(deltaBefore) != 0 {
		Fail(t, "unexpected balance delta after activation:", got, "want", deltaBefore)
	}

	// The activation runs once.
	statedb.AddBalance(account, funds, tracing.BalanceChangeUnspecified)
	Require(t, arbState.ActivateSelfDestructDebtJournalIfNecessary(activation.timestamp+1, statedb, config))
	if got := statedb.GetBalance(account); !got.Eq(funds) {
		Fail(t, "balance after a second call:", got, "want", funds)
	}
}

func TestSelfDestructDebtJournalActivationOtherChain(t *testing.T) {
	account := selfDestructDebtJournalActivations[apeChainMainnetID].burn[0]
	funds := uint256.NewInt(1_000_000_000_000)

	config := chaininfo.ArbitrumDevTestChainConfig()
	arbState, statedb := NewArbosMemoryBackedArbOSStateWithConfig(config)
	statedb.AddBalance(account, funds, tracing.BalanceChangeUnspecified)

	Require(t, arbState.ActivateSelfDestructDebtJournalIfNecessary(math.MaxUint64, statedb, config))
	if got := statedb.GetBalance(account); !got.Eq(funds) {
		Fail(t, "balance on another chain:", got, "want", funds)
	}
	active, err := arbState.selfDestructDebtJournal.Get()
	Require(t, err)
	if active != 0 {
		Fail(t, "flag set on another chain")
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
func TestSelfDestructDebtJournalFlagReachesGeth(t *testing.T) {
	activation := selfDestructDebtJournalActivations[apeChainMainnetID]
	funds := uint256.NewInt(5_000_000_000_000_000_000)
	config := configWithChainID(apeChainMainnetID)

	_, before := NewArbosMemoryBackedArbOSStateWithConfig(config)
	if got := revertedSelfDestructOfDelegate(before, funds); !got.Eq(funds) {
		Fail(t, "delegate balance before activation:", got, "want", funds)
	}

	arbState, after := NewArbosMemoryBackedArbOSStateWithConfig(config)
	Require(t, arbState.ActivateSelfDestructDebtJournalIfNecessary(activation.timestamp, after, config))
	if got := revertedSelfDestructOfDelegate(after, funds); !got.IsZero() {
		Fail(t, "delegate balance after activation:", got, "want 0")
	}
}
