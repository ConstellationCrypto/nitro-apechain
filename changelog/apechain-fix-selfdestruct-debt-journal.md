### Security
- ApeChain: journal the Debt reset in SelfDestruct from a one-time activation block, which also burns one unbacked balance.
- ApeChain: the same activation sets the APY to zero. After it, `ArbOwner.setApy` and `ArbOwner.setSharePrice` revert.
