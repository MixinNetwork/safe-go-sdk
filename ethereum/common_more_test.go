package ethereum

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/v2/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg/v2"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gofrs/uuid/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPrivateKey  = "04f3edf983ac636a65a842ce7c78d9aa706d3b113bce036f2b28f6dcb7ea9caf"
	testSafeAddress = "0x346607eb15821A4E194628444F3705c26C8E6eBe"
	testDestination = "0xA03A8590BB3A2cA5c747c8b99C63DA399424a055"
	testToken       = "0xc2132D05D31c914a87C6611C10748AEb04B58e8F"
)

func TestAssetKeysAndIDs(t *testing.T) {
	valid := "0xc2132d05d31c914a87c6611c10748aeb04b58e8f"
	assert.NoError(t, VerifyAssetKey(valid))
	for _, invalid := range []string{
		"0x1234",
		"c2132d05d31c914a87c6611c10748aeb04b58e8f",
		"0xC2132d05d31c914a87c6611c10748aeb04b58e8f",
		"0xzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz",
	} {
		t.Run(invalid, func(t *testing.T) {
			assert.Error(t, VerifyAssetKey(invalid))
		})
	}

	id := GenerateAssetId(ChainPolygon, strings.ToUpper(valid))
	parsed := uuid.Must(uuid.FromString(id))
	assert.Equal(t, byte(3), parsed.Version())
	assert.Equal(t, id, BuildChainAssetId(GetMixinChainID(ChainPolygon), valid))
	assert.Panics(t, func() { GenerateAssetId(99, valid) })
	assert.Panics(t, func() { GenerateAssetId(ChainEthereum, "invalid") })
}

func TestAmountsAndChainIDs(t *testing.T) {
	assert.Equal(t, big.NewInt(1_250_000), ParseAmount("1.25", 6))
	assert.Equal(t, "1.25", UnitAmount(big.NewInt(1_250_000), 6))
	assert.Equal(t, "-0.5", UnitAmount(big.NewInt(-5), 1))
	assert.Panics(t, func() { ParseAmount("not-a-number", 18) })
	assert.Panics(t, func() { ParseAmount("0.0000001", 6) })

	assert.Equal(t, int64(1), GetEvmChainID(ChainEthereum))
	assert.Equal(t, int64(73927), GetEvmChainID(ChainMVM))
	assert.Equal(t, int64(137), GetEvmChainID(ChainPolygon))
	assert.Equal(t, "43d61dcd-e413-450d-80b8-101d5e903357", GetMixinChainID(ChainEthereum))
	assert.Equal(t, "a0ffd769-5850-4b48-9651-d2ae44a3e64d", GetMixinChainID(ChainMVM))
	assert.Equal(t, "b7938396-3f94-4e0a-9179-d3440718156f", GetMixinChainID(ChainPolygon))
	assert.PanicsWithValue(t, int64(99), func() { GetEvmChainID(99) })
	assert.PanicsWithValue(t, int64(99), func() { GetMixinChainID(99) })
}

func TestEthereumAddressesAndKeys(t *testing.T) {
	assert.Equal(t, testDestination, NormalizeAddress(testDestination))
	assert.Equal(t, testDestination, NormalizeAddress("0xa03a8590bb3a2ca5c747c8b99c63da399424a055"))
	assert.Empty(t, NormalizeAddress(EthereumEmptyAddress))
	assert.Empty(t, NormalizeAddress("not-an-address"))

	private, err := crypto.HexToECDSA(testPrivateKey)
	require.NoError(t, err)
	wantAddress := crypto.PubkeyToAddress(private.PublicKey)
	gotAddress, err := PrivToAddress(testPrivateKey)
	require.NoError(t, err)
	assert.Equal(t, wantAddress, *gotAddress)
	_, err = PrivToAddress("invalid")
	assert.Error(t, err)

	compressed := hex.EncodeToString(crypto.CompressPubkey(&private.PublicKey))
	parsedAddress, err := ParseEthereumCompressedPublicKey(compressed)
	require.NoError(t, err)
	assert.Equal(t, wantAddress, *parsedAddress)
	assert.NoError(t, VerifyHolderKey(compressed))
	assert.Error(t, VerifyHolderKey("invalid"))

	master, err := hdkeychain.NewMaster(bytes.Repeat([]byte{8}, 32), &chaincfg.MainNetParams)
	require.NoError(t, err)
	publicMaster, err := master.Neuter()
	require.NoError(t, err)
	extendedAddress, err := ParseEthereumUncompressedPublicKey(publicMaster.String())
	require.NoError(t, err)
	ecPublic, err := publicMaster.ECPubKey()
	require.NoError(t, err)
	decompressed, err := crypto.DecompressPubkey(ecPublic.SerializeCompressed())
	require.NoError(t, err)
	assert.Equal(t, crypto.PubkeyToAddress(*decompressed), *extendedAddress)
}

func TestPredictSafeAddress(t *testing.T) {
	var keys [3]string
	for i := range keys {
		key, err := crypto.HexToECDSA(fmt.Sprintf("%064x", i+1))
		require.NoError(t, err)
		keys[i] = hex.EncodeToString(crypto.CompressPubkey(&key.PublicKey))
	}
	// Same fixture as Safe's TestAtomicSetupEncodingAndPrediction.
	address, err := PredictSafeAddress(keys[0], keys[1], keys[2], 24)
	require.NoError(t, err)
	require.Equal(t, "0x699D99b0167BE09aE39D7A214Fbae1C6eea108e9", address)
	swapped, err := PredictSafeAddress(keys[1], keys[0], keys[2], 24)
	require.NoError(t, err)
	require.Equal(t, address, swapped)
	otherObserver, err := PredictSafeAddress(keys[0], keys[2], keys[1], 24)
	require.NoError(t, err)
	require.NotEqual(t, address, otherObserver)
	for _, hours := range []uint16{1, 8760} {
		other, err := PredictSafeAddress(keys[0], keys[1], keys[2], hours)
		require.NoError(t, err)
		require.NotEqual(t, address, other)
	}
	for _, hours := range []uint16{0, 8761} {
		_, err = PredictSafeAddress(keys[0], keys[1], keys[2], hours)
		require.Error(t, err)
	}
	_, err = PredictSafeAddress(keys[0], keys[0], keys[2], 24)
	require.Error(t, err)
	_, err = PredictSafeAddress(keys[0], keys[1], "invalid", 24)
	require.Error(t, err)
}

func TestEthereumMessageSignatures(t *testing.T) {
	message := []byte("safe message")
	hash, err := HashMessageForSignature(hex.EncodeToString(message))
	require.NoError(t, err)
	assert.Len(t, hash, 32)
	_, err = HashMessageForSignature("invalid hex")
	assert.Error(t, err)

	private, err := crypto.HexToECDSA(testPrivateKey)
	require.NoError(t, err)
	signature, err := crypto.Sign(hash, private)
	require.NoError(t, err)
	public := hex.EncodeToString(crypto.CompressPubkey(&private.PublicKey))
	assert.NoError(t, VerifyHashSignature(public, hash, signature))
	signature = ProcessSignature(signature)
	assert.NoError(t, VerifyHashSignature(public, hash, signature))
	assert.NoError(t, VerifyMessageSignature(public, message, signature))
	assert.Error(t, VerifyHashSignature(public, bytes.Repeat([]byte{1}, 32), signature))
	assert.Error(t, VerifyHashSignature("not-hex", hash, signature))
	assert.EqualError(t, VerifyHashSignature(public, hash, []byte{1}), "invalid signature length 1")
	_, err = ParseEthereumCompressedPublicKey("zz")
	assert.Error(t, err)
	_, err = ParseEthereumUncompressedPublicKey("invalid")
	assert.Error(t, err)

	bytes32 := toBytes32(bytes.Repeat([]byte{0xab}, 32))
	assert.Equal(t, bytes.Repeat([]byte{0xab}, 32), bytes32[:])
	address, err := ParseEthereumCompressedPublicKey(public)
	require.NoError(t, err)
	assert.Equal(t, crypto.PubkeyToAddress(private.PublicKey), *address)
}

func TestVerifyMessageSignatureWithV(t *testing.T) {
	key, err := crypto.HexToECDSA(testPrivateKey)
	require.NoError(t, err)
	public := hex.EncodeToString(crypto.CompressPubkey(&key.PublicKey))
	for _, msg := range [][]byte{[]byte("safe message"), bytes.Repeat([]byte{1}, 32)} {
		hash, err := HashMessageForSignature(hex.EncodeToString(msg))
		require.NoError(t, err)
		sig, err := crypto.Sign(hash, key)
		require.NoError(t, err)
		sig = ProcessSignature(sig)
		for _, v := range []byte{0, 1, 27, 28, 31, 32, 255} {
			variant := bytes.Clone(sig)
			variant[64] = v
			require.NoError(t, VerifyMessageSignature(public, msg, variant))
			err = VerifyMessageSignatureWithV(public, msg, variant)
			if v == sig[64] {
				require.NoError(t, err)
			} else {
				require.Error(t, err, "V=%d", v)
			}
			require.Equal(t, v, variant[64])
		}
		require.Error(t, VerifyMessageSignatureWithV(public, msg, sig[:64]))
		require.Error(t, VerifyMessageSignatureWithV(public, msg, append(sig, 0)))
		require.Error(t, VerifyMessageSignatureWithV(public, []byte("other"), sig))
	}
}
