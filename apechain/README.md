# ApeChain image build

`apechain/build.sh` builds the image Caldera ships for ApeChain from the checked-out commit. Anyone with the same commit gets the same binaries and the same WASM machine. Image IDs still differ between hosts because Docker records build timestamps; compare module roots and `nitro --version`, not IDs.

## Image tag

`nitro-node:apechain-<version>-<short sha>`, e.g. `nitro-node:apechain-v3.9.9-6b534a4`. `<version>` is the upstream nitro release the branch is based on. The sha ties the image to its commit; the same value is in the `org.opencontainers.image.revision` label.

## Build

The script builds `linux/amd64` with `docker buildx` on any host. Off amd64, every stage runs under emulation and the build takes hours. A segfault in the Rust/WASM stage means the host's emulation cannot build it; build on an amd64 host instead. If the build host cannot reach GitHub, clone and `git submodule update --init --recursive` elsewhere, tar the tree including `.git`, and unpack it on the host. Delete macOS `._*` files before building; the script refuses to run if any exist. It also refuses a dirty tree or dirty submodules, since the sha in the tag would then not describe the build.

```
apechain/build.sh v3.12.4
```

After the build the script checks two things about the shipped machine: `module-root.txt` equals `EXPECTED_ROOT`, and `replay.wasm` contains ApeChain code. The second check is what catches an upstream machine masquerading as ours. Override `EXPECTED_ROOT` in the environment when a release intentionally changes the root.

## Carrying old machines

The staker needs the machine currently registered on L1, plus the new one during a `setWasmModuleRoot` transition. Pass a directory of prior machines as the second argument, one `<module-root>/` subdirectory each, holding `machine.v2.wavm.br`, `module-root.txt`, `until-host-io-state.bin`, and `replay.wasm`. `apechain/Dockerfile.validator` copies each into the new image, skips duplicates, and re-runs the prover check.

```
apechain/build.sh v3.12.4 ~/prior-machines
```

### Regenerating a pre-v3.11 machine

From v3.11 the prover reads `machine.v2.wavm.br`, a new serialization it cannot load from the old `machine.wavm.br`. The module root is unchanged, so an old machine can be regenerated with the new prover. The libraries must be the ones the old release was built with: upstream release libraries do not reproduce ApeChain's root (`user_host.wasm` differs).

1. Build `--target module-root-calc` from the old release's commit, and confirm its `module-root.txt` is the old root.
2. Copy `/workspace/target/machines/latest/*.wasm` out of that image.
3. Run the new image's prover on them, with the library order from the old Makefile:

```
prover replay.wasm --generate-binaries <out> -l forward.wasm -l soft-float.wasm -l wasi_stub.wasm -l host_io.wasm -l user_host.wasm -l arbcompress.wasm -l program_exec.wasm
```

4. Confirm `<out>/module-root.txt` is the old root, copy `replay.wasm` into `<out>`, and name the directory after the root.

## Push

Same tag to both registries.

```
docker tag nitro-node:apechain-v3.9.9-6b534a4 001138754299.dkr.ecr.us-west-2.amazonaws.com/nitro-node:apechain-v3.9.9-6b534a4
docker push 001138754299.dkr.ecr.us-west-2.amazonaws.com/nitro-node:apechain-v3.9.9-6b534a4
docker tag nitro-node:apechain-v3.9.9-6b534a4 public.ecr.aws/i6b2w2n6/nitro-node:apechain-v3.9.9-6b534a4
docker push public.ecr.aws/i6b2w2n6/nitro-node:apechain-v3.9.9-6b534a4
```
