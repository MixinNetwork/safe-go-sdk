package operation

import (
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/MixinNetwork/go-safe-sdk/ethereum"
	"github.com/ethereum/go-ethereum/accounts"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/stretchr/testify/require"
)

func TestEVMAccountApproval(t *testing.T) {
	// Safe's TestAtomicApprovalSignature uses this 24-hour proposal on both chains.
	const id = "0ca34767-3a70-4a28-afd9-51c9bce4ecf5"
	const address = "0x699D99b0167BE09aE39D7A214Fbae1C6eea108e9"
	const expectedSignature = "d40d4c0568eb753886534b34efe7428c2aa468d01f8512b142053cc25e5d4f601999fc3277208108380a937191363b78f6e675468044ab92b6365ec0a9f1bc591f"
	priv := fmt.Sprintf("%064x", 1)
	key, err := crypto.HexToECDSA(priv)
	require.NoError(t, err)
	holder := hex.EncodeToString(crypto.CompressPubkey(&key.PublicKey))
	text := []byte("APPROVE:" + id + ":" + address)
	message := ethereum.GetAccountApprovalHash(id, address)
	require.Equal(t, crypto.Keccak256(text), message)
	script := hex.EncodeToString(message)

	for _, chain := range []byte{SafeChainEthereum, SafeChainPolygon} {
		hash, err := HashMessageForSignature(script, chain)
		require.NoError(t, err)
		require.Equal(t, accounts.TextHash(message), hash)
		encoded, err := SignSafeMessage(script, priv, chain)
		require.NoError(t, err)
		require.Equal(t, expectedSignature, encoded)
		sig, err := hex.DecodeString(encoded)
		require.NoError(t, err)
		require.Len(t, sig, 65)
		require.Contains(t, []byte{31, 32}, sig[64])
		require.NoError(t, VerifySafeMessage(holder, message, sig, chain))
		require.Equal(t, expectedSignature, hex.EncodeToString(sig))
		// The 24-hour fixture has V=31. V=32 leaves R and S valid but recovers a different key.
		flipped := append([]byte(nil), sig...)
		flipped[64] = 32
		require.EqualError(t, VerifySafeMessage(holder, message, flipped, chain), "ethereum signature recovery id does not match signer")
		require.Error(t, VerifySafeMessage(holder, message, sig[:64], chain))
		require.Error(t, VerifySafeMessage(holder, message, append(sig, 0), chain))
		for _, v := range []byte{0, 1, 27, 28, 30, 33} {
			invalid := append([]byte(nil), sig...)
			invalid[64] = v
			require.Error(t, VerifySafeMessage(holder, message, invalid, chain), "V=%d", v)
		}
		require.Error(t, VerifySafeMessage(holder, text, sig, chain))
		require.Error(t, VerifySafeMessage(holder, []byte(script), sig, chain))
		other := ethereum.GetAccountApprovalHash(id, strings.ToLower(address))
		require.Error(t, VerifySafeMessage(holder, other, sig, chain))
		other = ethereum.GetAccountApprovalHash("67b91655-5d09-4686-a2e2-6419388e96e4", address)
		require.Error(t, VerifySafeMessage(holder, other, sig, chain))
	}
}
