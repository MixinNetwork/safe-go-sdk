package ethereum

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/MixinNetwork/go-safe-sdk/ethereum/abi"
	"github.com/btcsuite/btcd/btcutil/v2/hdkeychain"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// PredictSafeAddress computes the atomic Safe address from three compressed
// public keys and the proposal timelock in hours. It does not require an RPC.
func PredictSafeAddress(holder, signer, observer string, hours uint16) (string, error) {
	lock := time.Duration(hours) * time.Hour
	if lock < TimeLockMinimum || lock > TimeLockMaximum {
		return "", fmt.Errorf("invalid EVM timelock: %d hours", hours)
	}
	owners := make([]common.Address, 0, 3)
	for _, pub := range []string{holder, signer, observer} {
		owner, err := ParseEthereumCompressedPublicKey(pub)
		if err != nil {
			return "", err
		}
		if owner.Cmp(common.HexToAddress("0x01")) <= 0 || slices.Contains(owners, *owner) {
			return "", fmt.Errorf("invalid Safe owner %s", owner.Hex())
		}
		owners = append(owners, *owner)
	}
	observerAddress := owners[2]
	slices.SortFunc(owners, common.Address.Cmp)

	// MultiSendCallOnly resolves a zero target to the proxy being initialized.
	self := SafeTransaction{SafeAddress: EthereumEmptyAddress}
	data := self.GetEnableGuradData(observerAddress.Hex(), big.NewInt(int64(hours)))
	safeABI, err := abi.GnosisSafeMetaData.GetAbi()
	if err != nil {
		return "", err
	}
	initializer, err := safeABI.Pack("setup", owners, big.NewInt(2),
		common.HexToAddress(EthereumMultiSendCallOnlyAddress), data,
		common.HexToAddress(EthereumCompatibilityFallbackHandlerAddress),
		common.Address{}, big.NewInt(0), common.Address{})
	if err != nil {
		return "", err
	}
	salt := crypto.Keccak256Hash(crypto.Keccak256(initializer), common.FromHex(predeterminedSaltNonce))
	singleton := common.LeftPadBytes(common.FromHex(EthereumSafeL2Address), 32)
	codeHash := crypto.Keccak256(common.FromHex(accountContractCode), singleton)
	return crypto.CreateAddress2(common.HexToAddress(EthereumSafeProxyFactoryAddress), salt, codeHash).Hex(), nil
}

func GetSafeAccountGuard(rpc, address string) (string, error) {
	conn, abi, err := safeInit(rpc, address)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	bGuardOffet, err := hex.DecodeString(guardStorageSlot[2:])
	if err != nil {
		return "", err
	}
	bGuard, err := abi.GetStorageAt(nil, new(big.Int).SetBytes(bGuardOffet), new(big.Int).SetInt64(1))
	if err != nil {
		if strings.Contains(err.Error(), "no contract code at given address") {
			return "", nil
		}
		return "", err
	}
	guardAddress := common.BytesToAddress(bGuard)
	return guardAddress.Hex(), nil
}

func GetSafeLastTxTime(rpc, address string) (time.Time, error) {
	guardAddress, err := GetSafeAccountGuard(rpc, address)
	if err != nil {
		return time.Time{}, err
	}
	switch guardAddress {
	case "", EthereumEmptyAddress:
		panic(fmt.Errorf("safe %s is not deployed or guard is not enabled", address))
	}

	conn, abi, err := guardInit(rpc, guardAddress)
	if err != nil {
		return time.Time{}, err
	}
	defer conn.Close()

	addr := common.HexToAddress(address)
	timestamp, err := abi.SafeLastTxTime(nil, addr)
	if err != nil {
		return time.Time{}, err
	}
	t := time.Unix(timestamp.Int64(), 0)
	return t, nil
}

func GetOwners(rpc, address string) ([]common.Address, error) {
	conn, abi, err := safeInit(rpc, address)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	os, err := abi.GetOwners(nil)
	if err != nil {
		return nil, err
	}
	return os, nil
}

func VerifyHolderKey(public string) error {
	_, err := ParseEthereumCompressedPublicKey(public)
	return err
}

// VerifyMessageSignature verifies R and S for off-chain messages, ignoring V.
func VerifyMessageSignature(public string, msg, sig []byte) error {
	return verifyHashSignature(public, accounts.TextHash(msg), sig, false)
}

// VerifyMessageSignatureWithV also checks that V is 31 or 32 and recovers
// the expected compressed public key. Pass the Safe transaction message
// before applying the Ethereum signed message prefix.
func VerifyMessageSignatureWithV(public string, msg, sig []byte) error {
	return verifyHashSignature(public, accounts.TextHash(msg), sig, true)
}

// VerifyHashSignature verifies R and S in a 65-byte signature, ignoring V.
func VerifyHashSignature(public string, hash, sig []byte) error {
	return verifyHashSignature(public, hash, sig, false)
}

func verifyHashSignature(public string, hash, sig []byte, checkV bool) error {
	if len(sig) != 65 {
		return fmt.Errorf("invalid signature length %d", len(sig))
	}
	pub, err := hex.DecodeString(public)
	if err != nil {
		return err
	}
	if !crypto.VerifySignature(pub, hash, sig[:64]) {
		return fmt.Errorf("invalid ethereum signature")
	}
	if !checkV {
		return nil
	}
	if sig[64] != 31 && sig[64] != 32 {
		return fmt.Errorf("invalid ethereum signature recovery id %d", sig[64])
	}

	// Keep the original Safe signature intact for submission to the contract.
	recoverySig := bytes.Clone(sig)
	recoverySig[64] -= 31
	recovered, err := crypto.SigToPub(hash, recoverySig)
	if err != nil {
		return fmt.Errorf("recover ethereum signature: %w", err)
	}
	if !bytes.Equal(crypto.CompressPubkey(recovered), pub) {
		return fmt.Errorf("ethereum signature recovery id does not match signer")
	}
	return nil
}

func ParseEthereumCompressedPublicKey(public string) (*common.Address, error) {
	pub, err := hex.DecodeString(public)
	if err != nil {
		return nil, err
	}

	publicKey, err := crypto.DecompressPubkey(pub)
	if err != nil {
		return nil, err
	}

	addr := crypto.PubkeyToAddress(*publicKey)
	return &addr, nil
}

func ParseEthereumUncompressedPublicKey(public string) (*common.Address, error) {
	xPub, err := hdkeychain.NewKeyFromString(public)
	if err != nil {
		return nil, err
	}
	ecPub, err := xPub.ECPubKey()
	if err != nil {
		return nil, err
	}
	pub := ecPub.SerializeCompressed()

	publicKey, err := crypto.DecompressPubkey(pub)
	if err != nil {
		return nil, err
	}

	addr := crypto.PubkeyToAddress(*publicKey)
	return &addr, nil
}

func FetchSafeNonce(ctx context.Context, rpc, address string, height int64) (int64, error) {
	conn, abi, err := safeInit(rpc, address)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	opt := &bind.CallOpts{}
	if height > 0 {
		opt.BlockNumber = big.NewInt(height)
	}
	nonce, err := abi.Nonce(opt)
	if err != nil {
		return 0, err
	}
	return nonce.Int64(), nil
}
