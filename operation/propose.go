package operation

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/MixinNetwork/go-safe-sdk/ethereum"
	"github.com/MixinNetwork/go-safe-sdk/types"
	"github.com/gofrs/uuid/v5"
)

const (
	BitcoinAssetId = "c6d0c728-2624-429b-8e0d-d9d19b6592fa"
	PusdAssetId    = "31d2ea9c-95eb-3355-b65b-ba096853bc18"

	CurveSecp256k1ECDSABitcoin  = 1
	CurveSecp256k1ECDSAEthereum = 2
	CurveSecp256k1ECDSALitecoin = 100 + CurveSecp256k1ECDSABitcoin
	CurveSecp256k1ECDSAMVM      = 100 + CurveSecp256k1ECDSAEthereum
	CurveSecp256k1ECDSAPolygon  = 110 + CurveSecp256k1ECDSAEthereum

	// For all Bitcoin like chains
	ActionBitcoinSafeProposeAccount            = 110
	ActionBitcoinSafeApproveAccount            = 111
	ActionBitcoinSafeProposeTransaction        = 112
	ActionBitcoinSafeApproveTransaction        = 113
	ActionBitcoinSafeRevokeTransaction         = 114
	ActionBitcoinSafeCloseAccount              = 115
	ActionBitcoinSafeCloseAccountByInheritance = 116

	// For all Ethereum like chains
	ActionEthereumSafeProposeAccount            = 130
	ActionEthereumSafeApproveAccount            = 131
	ActionEthereumSafeProposeTransaction        = 132
	ActionEthereumSafeApproveTransaction        = 133
	ActionEthereumSafeRevokeTransaction         = 134
	ActionEthereumSafeCloseAccount              = 135
	ActionEthereumSafeRefundTransaction         = 136
	ActionEthereumSafeCloseAccountByInheritance = 137

	TransactionTypeNormal            = 0
	TransactionTypeRecovery          = 1
	TransactionTypeCancel            = 2
	TransactionTypeSetInheritance    = 3
	TransactionTypeRemoveInheritance = 4
)

func ProposeAccount(operationId, publicKey string, owners []string, threshold, chain byte, timeLock uint16) (*types.Operation, error) {
	var action, curve uint8
	switch chain {
	case SafeChainBitcoin:
		action = ActionBitcoinSafeProposeAccount
		curve = CurveSecp256k1ECDSABitcoin
	case SafeChainLitecoin:
		action = ActionBitcoinSafeProposeAccount
		curve = CurveSecp256k1ECDSALitecoin
	case SafeChainEthereum:
		action = ActionEthereumSafeProposeAccount
		curve = CurveSecp256k1ECDSAEthereum
	case SafeChainPolygon:
		action = ActionEthereumSafeProposeAccount
		curve = CurveSecp256k1ECDSAPolygon
	default:
		return nil, fmt.Errorf("invalid chain: %d", chain)
	}

	op := types.Operation{
		Id:     operationId,
		Type:   action,
		Curve:  curve,
		Public: publicKey,
	}

	var extra []byte
	if action == ActionEthereumSafeProposeAccount {
		lock := time.Duration(timeLock) * time.Hour
		if lock < ethereum.TimeLockMinimum || lock > ethereum.TimeLockMaximum {
			return nil, fmt.Errorf("invalid EVM timelock: %d hours", timeLock)
		}
		extra = []byte(ethereum.SafeAccountPrefix)
	}
	extra = binary.BigEndian.AppendUint16(extra, timeLock)
	extra = append(extra, threshold, byte(len(owners)))
	for _, o := range owners {
		uid, err := uuid.FromString(o)
		if err != nil {
			return nil, fmt.Errorf("invalid uuid %s", o)
		}
		extra = append(extra, uid.Bytes()...)
	}
	op.Extra = extra
	return &op, nil
}

func ProposeTransaction(operationId, publicKey string, typ byte, head, destination string, chain byte) (*types.Operation, error) {
	var action, curve uint8
	switch chain {
	case SafeChainBitcoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSABitcoin
	case SafeChainLitecoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSALitecoin
	case SafeChainEthereum:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAEthereum
	case SafeChainMVM:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAMVM
	case SafeChainPolygon:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAPolygon
	default:
		return nil, fmt.Errorf("invalid chain: %d", chain)
	}

	headID, err := uuid.FromString(head)
	if err != nil {
		return nil, fmt.Errorf("invalid head uuid %s", head)
	}
	extra := []byte{typ}
	extra = append(extra, headID.Bytes()...)
	extra = append(extra, []byte(destination)...)
	op := &types.Operation{
		Id:     operationId,
		Type:   action,
		Curve:  curve,
		Public: publicKey,
		Extra:  extra,
	}
	return op, nil
}

func ProposeBatchTransaction(operationId, publicKey string, typ byte, head string, hash []byte, chain byte) (*types.Operation, error) {
	var action, curve uint8
	switch chain {
	case SafeChainBitcoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSABitcoin
	case SafeChainLitecoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSALitecoin
	case SafeChainEthereum:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAEthereum
	case SafeChainMVM:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAMVM
	case SafeChainPolygon:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAPolygon
	default:
		return nil, fmt.Errorf("invalid chain: %d", chain)
	}

	headID, err := uuid.FromString(head)
	if err != nil {
		return nil, fmt.Errorf("invalid head uuid %s", head)
	}
	extra := []byte{typ}
	extra = append(extra, headID.Bytes()...)
	extra = append(extra, hash...)
	op := &types.Operation{
		Id:     operationId,
		Type:   action,
		Curve:  curve,
		Public: publicKey,
		Extra:  extra,
	}
	return op, nil
}

func ProposeCancelTransaction(operationId, publicKey string, head, destination string, chain byte, cancelId string) (*types.Operation, error) {
	var action, curve uint8
	switch chain {
	case SafeChainBitcoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSABitcoin
	case SafeChainLitecoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSALitecoin
	case SafeChainEthereum:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAEthereum
	case SafeChainMVM:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAMVM
	case SafeChainPolygon:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAPolygon
	default:
		return nil, fmt.Errorf("invalid chain: %d", chain)
	}

	cancelID, err := uuid.FromString(cancelId)
	if err != nil {
		return nil, fmt.Errorf("invalid cancel uuid %s", cancelId)
	}
	headID, err := uuid.FromString(head)
	if err != nil {
		return nil, fmt.Errorf("invalid head uuid %s", head)
	}
	extra := []byte{TransactionTypeCancel}
	extra = append(extra, cancelID.Bytes()...)
	extra = append(extra, headID.Bytes()...)
	extra = append(extra, []byte(destination)...)
	op := &types.Operation{
		Id:     operationId,
		Type:   action,
		Curve:  curve,
		Public: publicKey,
		Extra:  extra,
	}
	return op, nil
}

func ProposeInheritanceTransaction(operationId, publicKey string, typ byte, head, destination string, chain byte, lockID, hash string, duration uint16) (*types.Operation, error) {
	var action, curve uint8
	switch chain {
	case SafeChainBitcoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSABitcoin
	case SafeChainLitecoin:
		action = ActionBitcoinSafeProposeTransaction
		curve = CurveSecp256k1ECDSALitecoin
	case SafeChainEthereum:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAEthereum
	case SafeChainMVM:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAMVM
	case SafeChainPolygon:
		action = ActionEthereumSafeProposeTransaction
		curve = CurveSecp256k1ECDSAPolygon
	default:
		return nil, fmt.Errorf("invalid chain: %d", chain)
	}

	extra := []byte{typ}
	switch typ {
	case TransactionTypeSetInheritance:
		hashBytes, err := hex.DecodeString(hash)
		if err != nil {
			return nil, fmt.Errorf("invalid inheritance hash %s", hash)
		}
		extra = append(extra, hashBytes...)
		extra = append(extra, binary.BigEndian.AppendUint16(nil, duration)...)
	case TransactionTypeRemoveInheritance:
		lock, err := uuid.FromString(lockID)
		if err != nil {
			return nil, fmt.Errorf("invalid lock uuid %s", lockID)
		}
		extra = append(extra, lock.Bytes()...)
	default:
		return nil, fmt.Errorf("invalid inheritance tx type: %d", typ)
	}
	headID, err := uuid.FromString(head)
	if err != nil {
		return nil, fmt.Errorf("invalid head uuid %s", head)
	}
	extra = append(extra, headID.Bytes()...)
	extra = append(extra, []byte(destination)...)

	op := &types.Operation{
		Id:     operationId,
		Type:   action,
		Curve:  curve,
		Public: publicKey,
		Extra:  extra,
	}
	return op, nil
}
